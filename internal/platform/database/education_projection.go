package database

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"time"

	"github.com/hhhh-wang/starpage/internal/education"
	"github.com/jackc/pgx/v5"
)

type educationProjection struct {
	identityProjection
	Courses       map[string]*education.Course               `json:"courses"`
	Classes       map[string]*education.ClassGroup           `json:"classes"`
	Assignments   map[string]*education.Assignment           `json:"assignments"`
	Submissions   map[string]*education.AssignmentSubmission `json:"assignmentSubmissions"`
	Templates     map[string]*education.OrgTemplate          `json:"orgTemplates"`
	Exhibitions   map[string]*education.OrgExhibition        `json:"orgExhibitions"`
	Featured      map[string]*education.OrgFeaturedWork      `json:"orgFeaturedWorks"`
	Consultations map[string]*education.Consultation         `json:"consultations"`
	Progress      map[string]map[string]map[string]time.Time `json:"courseLessonProgress"`
}

func syncEducationProjection(ctx context.Context, tx pgx.Tx, payload, previousPayload []byte, initial bool) error {
	var current, previous educationProjection
	if err := json.Unmarshal(payload, &current); err != nil {
		return err
	}
	if len(previousPayload) > 0 {
		if err := json.Unmarshal(previousPayload, &previous); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.repository_projection','1',true)`); err != nil {
		return err
	}
	curriculumSchema, err := orgCurriculumCommandSchema(ctx, tx)
	if err != nil {
		return err
	}
	if initial && curriculumSchema {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.org_curriculum_backfill','1',true)`); err != nil {
			return err
		}
	}
	exhibitionSchema, err := orgExhibitionCommandSchema(ctx, tx)
	if err != nil {
		return err
	}
	if initial && exhibitionSchema {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.org_exhibition_initial_projection','1',true)`); err != nil {
			return err
		}
	}
	orgSchema, err := orgCommandSchema(ctx, tx)
	if err != nil {
		return err
	}
	orgInitial := initial
	if orgSchema {
		var marker int
		if err := tx.QueryRow(ctx, `SELECT org_command_projection_version FROM application_state WHERE id=$1`, applicationStateID).Scan(&marker); err != nil {
			return err
		}
		orgInitial = orgInitial || marker == 0
	}
	for _, id := range sortedIDs(current.Courses) {
		value := current.Courses[id]
		if value == nil || value.ID != id || value.SchoolID != "" && current.Organizations[value.SchoolID] == nil {
			return errors.New("education course ownership is invalid")
		}
		if !initial && projectionEqual(value, previous.Courses[id]) {
			continue
		}
		if err := setOwnerContext(ctx, tx, "", value.SchoolID); err != nil {
			return err
		}
		if initial || !projectionEqual(value, previous.Courses[id]) {
			fields := map[string]any{"id": id, "organization_id": nullableValue(value.SchoolID), "title": value.Title, "summary": value.Summary, "cover_url": value.CoverURL, "grade": value.Grade, "category": value.Category, "level": value.Level, "teacher_name": value.TeacherName, "teacher_title": value.TeacherTitle, "status": value.Status, "featured": value.Featured, "lesson_count": value.LessonCount, "duration_minutes": value.Duration, "student_count": value.StudentCount, "rating": value.Rating, "created_at": value.CreatedAt, "updated_at": value.UpdatedAt}
			if initial {
				if err := validateIdentityInitial(ctx, tx, "courses", id, fields, map[string]any{"lesson_count": 0, "duration_minutes": 0, "student_count": 0, "rating": 0}, false); err != nil {
					return err
				}
			}
			if err := upsertDomainFields(ctx, tx, "courses", "id", fields); err != nil {
				return err
			}
		}
		seen := map[string]bool{}
		for index, lesson := range value.Lessons {
			if lesson.ID == "" || seen[lesson.ID] {
				return errors.New("education lesson identity is invalid")
			}
			seen[lesson.ID] = true
			fields := map[string]any{"id": lesson.ID, "course_id": id, "title": lesson.Title, "summary": lesson.Summary, "duration_minutes": lesson.Duration, "video_url": lesson.VideoURL, "content": lesson.Content, "sort_order": index, "business_sort": lesson.Sort}
			if initial {
				expected := map[string]any{}
				for key, value := range fields {
					expected[key] = value
				}
				expected["sort_order"] = lesson.Sort
				if err := validateIdentityInitial(ctx, tx, "lessons", lesson.ID, expected, map[string]any{"business_sort": 0}, false); err != nil {
					return err
				}
			}
			if err := upsertDomainFields(ctx, tx, "lessons", "id", fields); err != nil {
				return err
			}
		}
		if old := previous.Courses[id]; old != nil {
			for _, lesson := range old.Lessons {
				if seen[lesson.ID] {
					continue
				}
				if _, err := tx.Exec(ctx, `DELETE FROM lessons WHERE id=$1 AND course_id=$2`, lesson.ID, id); err != nil {
					return err
				}
			}
		}
	}
	for _, id := range sortedIDs(current.Classes) {
		value := current.Classes[id]
		if value == nil || value.ID != id || current.Organizations[value.OrganizationID] == nil {
			return errors.New("education class ownership is invalid")
		}
		if err := setOwnerContext(ctx, tx, "", value.OrganizationID); err != nil {
			return err
		}
		fields := map[string]any{"id": id, "organization_id": value.OrganizationID, "name": value.Name, "grade": value.Grade, "teacher_id": nullableValue(value.TeacherID), "teacher_name": value.TeacherName, "student_count": value.StudentCount, "created_at": value.CreatedAt}
		if initial {
			if err := validateIdentityInitial(ctx, tx, "classes", id, fields, map[string]any{"teacher_name": "", "student_count": 0}, false); err != nil {
				return err
			}
		}
		if orgSchema && orgInitial && !initial {
			if err := validateIdentityInitial(ctx, tx, "classes", id, fields, map[string]any{"teacher_name": "", "student_count": 0}, false); err != nil {
				return err
			}
		}
		if err := upsertDomainFields(ctx, tx, "classes", "id", fields); err != nil {
			return err
		}
		wanted := map[string]bool{}
		for _, courseID := range value.CourseIDs {
			course := current.Courses[courseID]
			if course == nil || course.SchoolID != "" && course.SchoolID != value.OrganizationID {
				return errors.New("class course crosses its tenant")
			}
			wanted[courseID] = true
		}
		if err := syncEducationLinks(ctx, tx, "class_courses", "class_id", id, "course_id", wanted, orgInitial); err != nil {
			return err
		}
		if orgSchema {
			if err := setClassCourseOrder(ctx, tx, id, value.CourseIDs, orgInitial); err != nil {
				return err
			}
		}
	}
	for _, id := range sortedIDs(current.Members) {
		member := current.Members[id]
		if member == nil {
			return errors.New("education member is invalid")
		}
		if err := setOwnerContext(ctx, tx, member.UserID, member.OrganizationID); err != nil {
			return err
		}
		for _, classID := range member.ClassIDs {
			class := current.Classes[classID]
			if class == nil || class.OrganizationID != member.OrganizationID {
				return errors.New("class member crosses its tenant")
			}
			if _, err := tx.Exec(ctx, `INSERT INTO class_members(class_id,user_id,role) VALUES($1,$2,$3) ON CONFLICT(class_id,user_id) DO UPDATE SET role=EXCLUDED.role`, classID, member.UserID, member.Role); err != nil {
				return err
			}
		}
	}
	for _, id := range sortedIDs(current.Assignments) {
		value := current.Assignments[id]
		class := (*education.ClassGroup)(nil)
		if value != nil {
			class = current.Classes[value.ClassID]
		}
		if value == nil || value.ID != id || class == nil || class.OrganizationID != value.OrganizationID {
			return errors.New("assignment tenant is invalid")
		}
		if !initial && projectionEqual(value, previous.Assignments[id]) {
			continue
		}
		if err := setOwnerContext(ctx, tx, "", value.OrganizationID); err != nil {
			return err
		}
		fields := map[string]any{"id": id, "organization_id": value.OrganizationID, "class_id": value.ClassID, "course_id": nullableValue(value.CourseID), "title": value.Title, "description": value.Description, "due_at": value.DueAt, "status": value.Status, "submitted_count": value.SubmittedCount, "total_count": value.TotalCount, "created_at": value.CreatedAt}
		if initial {
			if err := validateIdentityInitial(ctx, tx, "assignments", id, fields, map[string]any{"submitted_count": 0, "total_count": 0}, false); err != nil {
				return err
			}
		}
		if err := upsertDomainFields(ctx, tx, "assignments", "id", fields); err != nil {
			return err
		}
	}
	for _, id := range sortedIDs(current.Submissions) {
		value := current.Submissions[id]
		if value == nil || value.ID != id {
			return errors.New("student submission is invalid")
		}
		assignment := current.Assignments[value.AssignmentID]
		student := current.Users[value.StudentID]
		if assignment == nil || student == nil || assignment.OrganizationID != value.OrganizationID || assignment.ClassID != value.ClassID || student.OrganizationID != value.OrganizationID {
			return errors.New("student submission crosses its tenant")
		}
		if !initial && projectionEqual(value, previous.Submissions[id]) {
			continue
		}
		if err := setOwnerContext(ctx, tx, value.StudentID, value.OrganizationID); err != nil {
			return err
		}
		fields := map[string]any{"id": id, "assignment_id": value.AssignmentID, "student_id": value.StudentID, "work_id": nullableValue(value.WorkID), "organization_id": value.OrganizationID, "class_id": value.ClassID, "student_name": value.StudentName, "content": value.Content, "status": value.Status, "comment": value.Feedback, "score": value.Score, "submitted_at": value.SubmittedAt, "graded_at": value.ReviewedAt, "reviewed_by_label": value.ReviewedBy}
		if initial {
			if err := validateIdentityInitial(ctx, tx, "submissions", id, fields, map[string]any{"organization_id": nil, "class_id": nil, "student_name": "", "content": "", "reviewed_by_label": ""}, false); err != nil {
				return err
			}
		}
		if err := upsertDomainFields(ctx, tx, "submissions", "id", fields); err != nil {
			return err
		}
	}
	for _, userID := range sortedIDs(current.Progress) {
		user := current.Users[userID]
		if user == nil {
			return errors.New("lesson progress user is missing")
		}
		if err := setOwnerContext(ctx, tx, userID, user.OrganizationID); err != nil {
			return err
		}
		for _, courseID := range sortedIDs(current.Progress[userID]) {
			course := current.Courses[courseID]
			if course == nil {
				return errors.New("lesson progress course is missing")
			}
			lessons := map[string]bool{}
			for _, lesson := range course.Lessons {
				lessons[lesson.ID] = true
			}
			for _, lessonID := range sortedIDs(current.Progress[userID][courseID]) {
				if !lessons[lessonID] {
					return errors.New("lesson progress references a removed lesson")
				}
				at := current.Progress[userID][courseID][lessonID]
				if _, err := tx.Exec(ctx, `INSERT INTO course_lesson_progress(user_id,course_id,lesson_id,completed_at) VALUES($1,$2,$3,$4) ON CONFLICT(user_id,course_id,lesson_id) DO UPDATE SET completed_at=EXCLUDED.completed_at`, userID, courseID, lessonID, at); err != nil {
					return err
				}
			}
		}
	}
	for _, userID := range sortedIDs(previous.Progress) {
		user := current.Users[userID]
		organizationID := ""
		if user != nil {
			organizationID = user.OrganizationID
		}
		if err := setOwnerContext(ctx, tx, userID, organizationID); err != nil {
			return err
		}
		for _, courseID := range sortedIDs(previous.Progress[userID]) {
			for _, lessonID := range sortedIDs(previous.Progress[userID][courseID]) {
				if _, ok := current.Progress[userID][courseID][lessonID]; ok {
					continue
				}
				if _, err := tx.Exec(ctx, `DELETE FROM course_lesson_progress WHERE user_id=$1 AND course_id=$2 AND lesson_id=$3`, userID, courseID, lessonID); err != nil {
					return err
				}
			}
		}
	}
	for _, id := range sortedIDs(current.Templates) {
		value := current.Templates[id]
		if value == nil || value.ID != id || current.Organizations[value.OrganizationID] == nil {
			return errors.New("institution template tenant is invalid")
		}
		if !initial && projectionEqual(value, previous.Templates[id]) {
			continue
		}
		if err := setOwnerContext(ctx, tx, "", value.OrganizationID); err != nil {
			return err
		}
		tags := value.Tags
		if tags == nil {
			tags = []string{}
		}
		fields := map[string]any{"id": id, "organization_id": value.OrganizationID, "title": value.Title, "type": value.Type, "grade": value.Grade, "subject": value.Subject, "summary": value.Summary, "content": value.Content, "tags": tags, "status": value.Status, "usage_count": value.UsageCount, "created_by": value.CreatedBy, "created_at": value.CreatedAt, "updated_at": value.UpdatedAt}
		if initial {
			if err := validateIdentityInitial(ctx, tx, "org_templates", id, fields, nil, false); err != nil {
				return err
			}
		}
		if err := upsertDomainFields(ctx, tx, "org_templates", "id", fields); err != nil {
			return err
		}
	}
	for _, id := range sortedIDs(previous.Templates) {
		if current.Templates[id] != nil {
			continue
		}
		value := previous.Templates[id]
		if value == nil {
			return errors.New("previous template is invalid")
		}
		if err := setOwnerContext(ctx, tx, "", value.OrganizationID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM org_templates WHERE id=$1 AND organization_id=$2`, id, value.OrganizationID); err != nil {
			return err
		}
	}
	if !initial && exhibitionSchema {
		if err := syncOrgExhibitionCommandProjection(ctx, tx, payload, previousPayload, false); err != nil {
			return err
		}
	} else {
		for _, id := range sortedIDs(current.Exhibitions) {
			value := current.Exhibitions[id]
			if value == nil || value.ID != id || current.Organizations[value.OrganizationID] == nil {
				return errors.New("institution exhibition tenant is invalid")
			}
			if !initial && projectionEqual(value, previous.Exhibitions[id]) {
				continue
			}
			if err := setOwnerContext(ctx, tx, "", value.OrganizationID); err != nil {
				return err
			}
			fields := map[string]any{"id": id, "organization_id": value.OrganizationID, "title": value.Title, "description": value.Description, "cover_url": value.CoverURL, "work_ids": value.WorkIDs, "start_at": value.StartAt, "end_at": value.EndAt, "status": value.Status, "sort": value.Sort, "created_by": value.CreatedBy, "created_at": value.CreatedAt, "updated_at": value.UpdatedAt}
			if initial {
				if err := validateIdentityInitial(ctx, tx, "org_exhibitions", id, fields, nil, false); err != nil {
					return err
				}
			}
			if err := upsertDomainFields(ctx, tx, "org_exhibitions", "id", fields); err != nil {
				return err
			}
		}
		for _, id := range sortedIDs(previous.Exhibitions) {
			if current.Exhibitions[id] != nil {
				continue
			}
			value := previous.Exhibitions[id]
			if value == nil {
				return errors.New("previous exhibition is invalid")
			}
			if err := setOwnerContext(ctx, tx, "", value.OrganizationID); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `DELETE FROM org_exhibitions WHERE id=$1 AND organization_id=$2`, id, value.OrganizationID); err != nil {
				return err
			}
		}
		if initial && exhibitionSchema {
			if err := syncOrgExhibitionCommandProjection(ctx, tx, payload, previousPayload, true); err != nil {
				return err
			}
		}
	}
	for _, key := range sortedIDs(current.Featured) {
		value := current.Featured[key]
		if value == nil || current.Works[value.WorkID] == nil || current.Organizations[value.OrganizationID] == nil {
			return errors.New("featured work reference is invalid")
		}
		if err := setOwnerContext(ctx, tx, "", value.OrganizationID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO org_featured_works(organization_id,work_id,note,sort,featured_by,featured_at) VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT(organization_id,work_id) DO UPDATE SET note=EXCLUDED.note,sort=EXCLUDED.sort,featured_by=EXCLUDED.featured_by,featured_at=EXCLUDED.featured_at`, value.OrganizationID, value.WorkID, value.Note, value.Sort, value.FeaturedBy, value.FeaturedAt); err != nil {
			return err
		}
	}
	for _, key := range sortedIDs(previous.Featured) {
		if current.Featured[key] != nil {
			continue
		}
		value := previous.Featured[key]
		if value == nil {
			return errors.New("previous featured work is invalid")
		}
		if err := setOwnerContext(ctx, tx, "", value.OrganizationID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM org_featured_works WHERE organization_id=$1 AND work_id=$2`, value.OrganizationID, value.WorkID); err != nil {
			return err
		}
	}
	consultationIDs := map[string]bool{}
	for _, key := range sortedIDs(current.Consultations) {
		value := current.Consultations[key]
		if value == nil || value.ID == "" || consultationIDs[value.ID] {
			return errors.New("consultation is invalid")
		}
		consultationIDs[value.ID] = true
		id := value.ID
		if !initial && projectionEqual(value, previous.Consultations[key]) {
			continue
		}
		fields := map[string]any{"id": id, "request_key": value.RequestKey, "school": value.School, "contact": value.Contact, "phone": value.Phone, "needs": value.Needs, "status": value.Status, "created_at": value.CreatedAt}
		if initial {
			if err := validateIdentityInitial(ctx, tx, "consultations", id, fields, nil, false); err != nil {
				return err
			}
		}
		if err := upsertDomainFields(ctx, tx, "consultations", "id", fields); err != nil {
			return err
		}
	}
	_, err = tx.Exec(ctx, `UPDATE application_state SET education_projection_version=1 WHERE id=$1`, applicationStateID)
	return err
}

func syncEducationLinks(ctx context.Context, tx pgx.Tx, table, key, id, child string, wanted map[string]bool, initial bool) error {
	if table != "class_courses" || key != "class_id" || child != "course_id" {
		return errors.New("unsupported education association")
	}
	rows, err := tx.Query(ctx, `SELECT course_id FROM class_courses WHERE class_id=$1`, id)
	if err != nil {
		return err
	}
	existing := map[string]bool{}
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			rows.Close()
			return err
		}
		existing[value] = true
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	if initial && len(existing) > 0 && !reflect.DeepEqual(existing, wanted) {
		return errors.New("existing class courses conflict with snapshot")
	}
	for _, value := range sortedIDs(existing) {
		if wanted[value] {
			continue
		}
		if _, err := tx.Exec(ctx, `DELETE FROM class_courses WHERE class_id=$1 AND course_id=$2`, id, value); err != nil {
			return err
		}
	}
	for _, value := range sortedIDs(wanted) {
		if existing[value] {
			continue
		}
		if _, err := tx.Exec(ctx, `INSERT INTO class_courses(class_id,course_id) VALUES($1,$2)`, id, value); err != nil {
			return err
		}
	}
	return nil
}

func syncEducationClassAnchors(ctx context.Context, tx pgx.Tx, payload, previousPayload []byte, initial bool) error {
	var current, previous struct {
		Classes map[string]*education.ClassGroup `json:"classes"`
	}
	if err := json.Unmarshal(payload, &current); err != nil {
		return err
	}
	if len(previousPayload) > 0 {
		if err := json.Unmarshal(previousPayload, &previous); err != nil {
			return err
		}
	}
	for _, id := range sortedIDs(current.Classes) {
		class := current.Classes[id]
		if class == nil || class.ID != id || class.OrganizationID == "" {
			return errors.New("education class anchor is invalid")
		}
		if !initial && projectionEqual(class, previous.Classes[id]) {
			continue
		}
		if err := setOwnerContext(ctx, tx, "", class.OrganizationID); err != nil {
			return err
		}
		if initial {
			matches, err := existingProjectionRow(ctx, tx, "classes", id, map[string]any{"organization_id": class.OrganizationID, "name": class.Name, "grade": class.Grade, "teacher_id": nullableValue(class.TeacherID), "created_at": class.CreatedAt})
			if err != nil {
				return err
			}
			if matches {
				continue
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO classes(id,organization_id,name,grade,teacher_id,created_at) VALUES($1,$2,$3,$4,NULLIF($5,''),$6)
 ON CONFLICT(id) DO UPDATE SET name=EXCLUDED.name,grade=EXCLUDED.grade,teacher_id=EXCLUDED.teacher_id WHERE classes.organization_id=EXCLUDED.organization_id`, id, class.OrganizationID, class.Name, class.Grade, class.TeacherID, class.CreatedAt); err != nil {
			return err
		}
	}
	return nil
}
