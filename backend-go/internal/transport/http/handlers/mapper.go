package handlers

import (
	"backend-go/internal/domain"
	"backend-go/internal/gen/openapi"
	"time"
)

func toAuthTokenResponse(res domain.AuthResult) openapi.AuthTokenResponse {
	return openapi.AuthTokenResponse{
		AccessToken: res.AccessToken,
		ExpiresIn:   res.ExpiresIn,
		TokenType:   openapi.Bearer,
		User:        toUser(res.User),
	}
}

func toUser(u domain.User) openapi.User {
	return openapi.User{
		Id:          u.ID,
		Login:       u.Login,
		Role:        openapi.UserRole(u.Role),
		DisplayName: u.DisplayName,
		GroupName:   u.GroupName,
		CreatedAt:   u.CreatedAt.UTC(),
	}
}

func toTopic(t domain.Topic, now time.Time) openapi.Topic {
	return openapi.Topic{
		Id:               t.ID,
		Title:            t.Title,
		DeadlineAt:       t.DeadlineAt.UTC(),
		IsDeadlinePassed: t.IsDeadlinePassed(now),
		CreatedAt:        t.CreatedAt.UTC(),
		GostProfile: openapi.GostProfileSummary{
			Id:         t.GostProfile.ID,
			Code:       t.GostProfile.Code,
			Name:       t.GostProfile.Name,
			Department: t.GostProfile.Department,
			UpdatedAt:  t.GostProfile.UpdatedAt.UTC(),
		},
	}
}

func toSubmissionDetail(d domain.SubmissionDetail) openapi.SubmissionDetail {
	s := d.Submission
	status := s.Status
	comments := make([]openapi.TeacherComment, 0, len(d.Comments))
	for _, c := range d.Comments {
		comments = append(comments, toTeacherComment(c, s.UploadedAt))
	}
	return openapi.SubmissionDetail{
		Id:      s.ID,
		TopicId: s.TopicID,
		Student: openapi.StudentSummary{
			Id:          d.Student.ID,
			DisplayName: d.Student.DisplayName,
			GroupName:   d.Student.GroupName,
		},
		FileName:      s.FileName,
		FileFormat:    openapi.FileFormat(s.FileFormat),
		Status:        openapi.SubmissionStatus(s.Status),
		DisplayStatus: openapi.DisplaySubmissionStatus(domain.DisplayStatus(&status)),
		UploadCount:   s.UploadCount,
		UploadedAt:    s.UploadedAt.UTC(),
		CreatedAt:     s.CreatedAt.UTC(),
		UpdatedAt:     s.UpdatedAt.UTC(),
		GostReport:    toGostReport(d.Report.Gost),
		AiReport:      toAiReport(d.Report.AI),
		Comments:      comments,
	}
}

func toTeacherComment(c domain.TeacherComment, currentUploadedAt time.Time) openapi.TeacherComment {
	return openapi.TeacherComment{
		Id:                   c.ID,
		SubmissionId:         c.SubmissionID,
		TeacherId:            c.TeacherID,
		TeacherDisplayName:   c.TeacherDisplayName,
		CommentText:          c.CommentText,
		SubmissionUploadedAt: c.SubmissionUploadedAt.UTC(),
		IsForCurrentVersion:  c.IsForCurrentVersion(currentUploadedAt),
		CreatedAt:            c.CreatedAt.UTC(),
	}
}

func toGostReport(g domain.GostReport) openapi.GostReport {
	issues := make([]openapi.GostIssue, 0, len(g.Issues))
	for _, i := range g.Issues {
		issues = append(issues, openapi.GostIssue{
			RuleCode:       i.RuleCode,
			Severity:       openapi.IssueSeverity(i.Severity),
			Message:        i.Message,
			Chapter:        i.Chapter,
			Quote:          i.Quote,
			Expected:       i.Expected,
			Actual:         i.Actual,
			ParagraphIndex: i.ParagraphIndex,
		})
	}
	return openapi.GostReport{
		Status:        openapi.GostStatus(g.Status),
		ErrorsCount:   g.ErrorsCount,
		WarningsCount: g.WarningsCount,
		Issues:        issues,
	}
}

func toAiReport(a domain.AiReport) openapi.AiReport {
	chunks := make([]openapi.FlaggedChunk, 0, len(a.FlaggedChunks))
	for _, c := range a.FlaggedChunks {
		chunks = append(chunks, openapi.FlaggedChunk{
			StartChar:     c.StartChar,
			EndChar:       c.EndChar,
			Quote:         c.Quote,
			AiProbability: c.AiProbability,
		})
	}
	return openapi.AiReport{
		Status:             openapi.MlStatus(a.Status),
		AiProbabilityScore: a.AiProbabilityScore,
		Band:               castPtr[openapi.AiBand](a.Band),
		Confidence:         castPtr[openapi.AiConfidence](a.Confidence),
		ModelVersion:       a.ModelVersion,
		Message:            a.Message,
		FlaggedChunks:      chunks,
	}
}

func toDraftCheck(c domain.DraftCheck) openapi.DraftCheckResponse {
	resp := openapi.DraftCheckResponse{
		Id:          c.ID,
		OwnerUserId: c.OwnerUserID,
		Mode:        openapi.DraftCheckMode(c.Mode),
		FileName:    c.FileName,
		CreatedAt:   c.CreatedAt.UTC(),
		ExpiresAt:   utcPtr(c.ExpiresAt),
	}
	if c.GostReport != nil {
		g := toGostReport(*c.GostReport)
		resp.GostReport = &g
	}
	if c.AiReport != nil {
		a := toAiReport(*c.AiReport)
		resp.AiReport = &a
	}
	return resp
}

func toStudentSubmissionList(l domain.StudentSubmissionList, now time.Time) openapi.StudentSubmissionListResponse {
	items := make([]openapi.StudentSubmissionListItem, 0, len(l.Items))
	for _, it := range l.Items {
		items = append(items, openapi.StudentSubmissionListItem{
			StudentId:          it.StudentID,
			StudentDisplayName: it.StudentDisplayName,
			StudentGroupName:   it.StudentGroupName,
			SubmissionId:       it.SubmissionID,
			SubmissionStatus:   castPtr[openapi.SubmissionStatus](it.SubmissionStatus),
			DisplayStatus:      openapi.DisplaySubmissionStatus(domain.DisplayStatus(it.SubmissionStatus)),
			FileName:           it.FileName,
			UploadCount:        it.UploadCount,
			UploadedAt:         utcPtr(it.UploadedAt),
			GostStatus:         castPtr[openapi.GostStatus](it.GostStatus),
			MlStatus:           castPtr[openapi.MlStatus](it.MlStatus),
			AiProbabilityScore: it.AiProbabilityScore,
		})
	}
	return openapi.StudentSubmissionListResponse{
		Topic: toTopic(l.Topic, now),
		Items: items,
	}
}

func toAdminDashboardStats(s domain.AdminDashboardStats) openapi.AdminDashboardStats {
	groups := make([]openapi.GroupStats, 0, len(s.Groups))
	for _, g := range s.Groups {
		groups = append(groups, openapi.GroupStats{
			GroupName: g.GroupName,
			Metrics:   toMetrics(g.Metrics),
		})
	}
	return openapi.AdminDashboardStats{
		TopicId:    s.TopicID,
		TopicTitle: s.TopicTitle,
		DeadlineAt: s.DeadlineAt.UTC(),
		Overall:    toMetrics(s.Overall),
		Groups:     groups,
	}
}

func toMetrics(m domain.MetricsSummary) openapi.MetricsSummary {
	return openapi.MetricsSummary{
		TotalStudents:     m.TotalStudents,
		SubmittedCount:    m.SubmittedCount,
		EvaluatedCount:    m.EvaluatedCount,
		GostPassedCount:   m.GostPassedCount,
		AiCheckedCount:    m.AiCheckedCount,
		SubmittedPercent:  m.SubmittedPercent,
		GostPassedPercent: m.GostPassedPercent,
		AverageAiPercent:  m.AverageAiPercent,
	}
}

func castPtr[To ~string, From ~string](p *From) *To {
	if p == nil {
		return nil
	}
	v := To(*p)
	return &v
}

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}

func utcPtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	v := t.UTC()
	return &v
}
