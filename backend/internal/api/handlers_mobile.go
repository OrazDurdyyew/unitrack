package api

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/OrazDurdyyew/unitrack/backend/internal/api/gen"
	"github.com/OrazDurdyyew/unitrack/backend/internal/apk"
	platformauth "github.com/OrazDurdyyew/unitrack/backend/internal/platform/auth"
	"github.com/OrazDurdyyew/unitrack/backend/internal/platform/httpserver"
	syncpkg "github.com/OrazDurdyyew/unitrack/backend/internal/sync"
)

func (s *Server) GetSyncChanges(w http.ResponseWriter, r *http.Request, params gen.GetSyncChangesParams) {
	claims, ok := platformauth.RequirePermission(w, r, "")
	if !ok {
		return
	}
	if s.syncSvc == nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Сервис синхронизации недоступен", "")
		return
	}
	curatorID := claimsUserID(claims)
	res, err := s.syncSvc.Changes(r.Context(), syncpkg.ChangesInput{
		UpdatedSince: params.UpdatedSince,
		Scope:        platformauth.ScopeForRole(claims.Role),
		FacultyID:    claimsFacultyID(claims),
		CuratorID:    &curatorID,
	})
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка синхронизации данных", "")
		return
	}

	faculties := make([]gen.SyncFaculty, 0, len(res.Faculties))
	for _, f := range res.Faculties {
		faculties = append(faculties, gen.SyncFaculty{
			Id:                   f.ID,
			Code:                 f.Code,
			Name:                 f.Name,
			IsActive:             f.IsActive,
			DormitoryCheckMode:   f.DormitoryCheckMode,
			DefaultDurationYears: f.DefaultDurationYears,
			UpdatedAt:            f.UpdatedAt,
		})
	}
	dormitories := make([]gen.SyncDormitory, 0, len(res.Dormitories))
	for _, d := range res.Dormitories {
		dormitories = append(dormitories, gen.SyncDormitory{
			Id:        d.ID,
			Name:      d.Name,
			IsActive:  d.IsActive,
			UpdatedAt: d.UpdatedAt,
		})
	}
	years := make([]gen.SyncAcademicYear, 0, len(res.AcademicYears))
	for _, y := range res.AcademicYears {
		years = append(years, gen.SyncAcademicYear{
			Id:        y.ID,
			Name:      y.Name,
			StartYear: y.StartYear,
			StartsAt:  toOpenAPIDate(y.StartsAt),
			EndsAt:    toOpenAPIDate(y.EndsAt),
			IsCurrent: y.IsCurrent,
			UpdatedAt: y.UpdatedAt,
		})
	}
	groups := make([]gen.SyncStudyGroup, 0, len(res.StudyGroups))
	for _, g := range res.StudyGroups {
		groups = append(groups, gen.SyncStudyGroup{
			Id:                     g.ID,
			FacultyId:              g.FacultyID,
			Name:                   g.Name,
			AdmissionYear:          g.AdmissionYear,
			Course:                 g.Course,
			DurationYears:          g.DurationYears,
			EffectiveDurationYears: g.EffectiveDurationYears,
			Shift:                  g.Shift,
			CuratorId:              g.CuratorID,
			Status:                 g.Status,
			UpdatedAt:              g.UpdatedAt,
		})
	}
	studentsList := make([]gen.SyncStudent, 0, len(res.Students))
	for _, st := range res.Students {
		studentsList = append(studentsList, gen.SyncStudent{
			Id:                st.ID,
			FullName:          st.FullName,
			StudentCardNumber: st.StudentCardNumber,
			GroupId:           st.GroupID,
			IsGroupLeader:     st.IsGroupLeader,
			DormitoryId:       st.DormitoryID,
			DormitoryRoom:     st.DormitoryRoom,
			Status:            st.Status,
			IsActive:          st.IsActive,
			UpdatedAt:         st.UpdatedAt,
		})
	}
	reportTypes := make([]gen.SyncReportType, 0, len(res.ReportTypes))
	for _, rt := range res.ReportTypes {
		reportTypes = append(reportTypes, gen.SyncReportType{
			Id:                  rt.ID,
			Code:                rt.Code,
			Name:                rt.Name,
			FacultyId:           rt.FacultyID,
			RequiresTitle:       rt.RequiresTitle,
			DormitoryOnly:       rt.DormitoryOnly,
			ExpectedDaily:       rt.ExpectedDaily,
			DueTime:             rt.DueTime,
			Weekdays:            rt.Weekdays,
			AllowMultiplePerDay: rt.AllowMultiplePerDay,
			IsActive:            rt.IsActive,
			UpdatedAt:           rt.UpdatedAt,
		})
	}
	reasonsList := make([]gen.SyncAbsenceReason, 0, len(res.AbsenceReasons))
	for _, ar := range res.AbsenceReasons {
		reasonsList = append(reasonsList, gen.SyncAbsenceReason{
			Id:               ar.ID,
			Code:             ar.Code,
			Name:             ar.Name,
			RequiresDocument: ar.RequiresDocument,
			RequiresComment:  ar.RequiresComment,
			CountsAsAbsence:  ar.CountsAsAbsence,
			SortOrder:        ar.SortOrder,
			IsActive:         ar.IsActive,
			UpdatedAt:        ar.UpdatedAt,
		})
	}

	httpserver.WriteJSON(w, http.StatusOK, gen.SyncChangesResponse{
		ServerTime:     res.ServerTime,
		FullSync:       res.FullSync,
		Faculties:      faculties,
		Dormitories:    dormitories,
		AcademicYears:  years,
		StudyGroups:    groups,
		Students:       studentsList,
		ReportTypes:    reportTypes,
		AbsenceReasons: reasonsList,
	})
}

func mapAppRelease(r apk.Release) gen.AppRelease {
	return gen.AppRelease{
		Id:             r.ID,
		Platform:       gen.AppPlatform(r.Platform),
		VersionCode:    r.VersionCode,
		VersionName:    r.VersionName,
		MinVersionCode: r.MinVersionCode,
		DownloadUrl:    r.DownloadURL,
		Sha256:         r.SHA256,
		ReleaseNotes:   r.ReleaseNotes,
		FileSizeBytes:  r.FileSizeBytes,
		PublishedAt:    r.PublishedAt,
	}
}

func (s *Server) GetLatestApk(w http.ResponseWriter, r *http.Request, params gen.GetLatestApkParams) {
	if s.apkSvc == nil {
		httpserver.WriteProblem(w, r, http.StatusNotFound, "not_found", "Сервис релизов не настроен", "")
		return
	}
	platform := "android"
	if params.Platform != nil {
		platform = string(*params.Platform)
	}
	rel, err := s.apkSvc.Latest(r.Context(), platform)
	if errors.Is(err, apk.ErrValidation) {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "validation_error", "Некорректная платформа", err.Error())
		return
	}
	if errors.Is(err, apk.ErrNotFound) {
		httpserver.WriteProblem(w, r, http.StatusNotFound, "not_found", "Опубликованные релизы отсутствуют", "")
		return
	}
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка чтения релиза", "")
		return
	}
	httpserver.WriteJSON(w, http.StatusOK, mapAppRelease(rel))
}

func (s *Server) PublishApkRelease(w http.ResponseWriter, r *http.Request) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermStructureWrite)
	if !ok {
		return
	}
	if s.apkSvc == nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Сервис релизов не настроен", "")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, apk.MaxAPKBytes+(2<<20))
	if err := r.ParseMultipartForm(apk.MaxAPKBytes + (1 << 20)); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			httpserver.WriteProblem(w, r, http.StatusRequestEntityTooLarge, "file_too_large", "Размер файла релиза превышает 100 МБ", "")
			return
		}
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Некорректная форма multipart/form-data", "")
		return
	}

	verCode, err := strconv.Atoi(strings.TrimSpace(r.FormValue("version_code")))
	if err != nil || verCode < 1 {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "validation_error", "Укажите корректный version_code >= 1", "")
		return
	}
	minVerCode := 1
	if rawMin := strings.TrimSpace(r.FormValue("min_version_code")); rawMin != "" {
		mv, mvErr := strconv.Atoi(rawMin)
		if mvErr != nil || mv < 1 {
			httpserver.WriteProblem(w, r, http.StatusBadRequest, "validation_error", "Укажите корректный min_version_code >= 1", "")
			return
		}
		minVerCode = mv
	}

	var fileName string
	var fileData []byte
	file, header, err := r.FormFile("file")
	if err == nil {
		defer func() { _ = file.Close() }()
		if header != nil {
			fileName = filepath.Base(header.Filename)
		}
		data, rErr := io.ReadAll(io.LimitReader(file, apk.MaxAPKBytes+1))
		if rErr != nil {
			httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Ошибка чтения файла релиза", "")
			return
		}
		if len(data) > apk.MaxAPKBytes {
			httpserver.WriteProblem(w, r, http.StatusRequestEntityTooLarge, "file_too_large", "Размер файла релиза превышает 100 МБ", "")
			return
		}
		fileData = data
	}

	rel, err := s.apkSvc.Publish(r.Context(), apk.PublishInput{
		Platform:       r.FormValue("platform"),
		VersionCode:    verCode,
		VersionName:    r.FormValue("version_name"),
		MinVersionCode: minVerCode,
		DownloadURL:    r.FormValue("download_url"),
		ReleaseNotes:   r.FormValue("release_notes"),
		FileName:       fileName,
		FileData:       fileData,
	})
	if errors.Is(err, apk.ErrTooLarge) {
		httpserver.WriteProblem(w, r, http.StatusRequestEntityTooLarge, "file_too_large", "Размер файла релиза превышает 100 МБ", "")
		return
	}
	if errors.Is(err, apk.ErrConflict) {
		httpserver.WriteProblem(w, r, http.StatusConflict, "conflict", "Релиз с таким version_code уже существует", "")
		return
	}
	if errors.Is(err, apk.ErrValidation) {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "validation_error", "Ошибка валидации релиза", err.Error())
		return
	}
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка публикации релиза", "")
		return
	}

	actorID := claimsUserID(claims)
	s.recordAudit(r, actorID, "created", "app_release", &rel.ID, map[string]any{
		"platform":     rel.Platform,
		"version_code": rel.VersionCode,
		"version_name": rel.VersionName,
	})
	httpserver.WriteJSON(w, http.StatusCreated, mapAppRelease(rel))
}

func (s *Server) DownloadApkRelease(w http.ResponseWriter, r *http.Request, id openapi_types.UUID) {
	if s.apkSvc == nil {
		httpserver.WriteProblem(w, r, http.StatusNotFound, "not_found", "Файл релиза не найден", "")
		return
	}
	dl, err := s.apkSvc.Download(r.Context(), id)
	if errors.Is(err, apk.ErrNotFound) {
		httpserver.WriteProblem(w, r, http.StatusNotFound, "not_found", "Файл релиза не найден", "")
		return
	}
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка чтения файла релиза", "")
		return
	}
	safeName := strings.NewReplacer(`"`, "", "\r", "", "\n", "", "/", "_", `\`, "_").Replace(filepath.Base(dl.FileName))
	w.Header().Set("Content-Type", "application/vnd.android.package-archive")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, safeName))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Length", strconv.Itoa(len(dl.Data)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(dl.Data)
}
