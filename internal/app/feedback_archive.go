package app

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/hhhh-wang/starpage/internal/cms"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/media"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

type FeedbackArchive struct {
	Body            []byte
	Filename        string
	FeedbackCount   int
	AttachmentCount int
}

func (s *Service) ExportFeedbackArchive(actor identity.Actor, status string) (*FeedbackArchive, error) {
	status = strings.ToLower(strings.TrimSpace(status))
	switch status {
	case "", "all":
		status = ""
	case "pending", "processing", "resolved", "rejected":
	default:
		return nil, apperr.BadRequest("反馈归档状态无效")
	}

	s.mu.RLock()
	actor, permissionErr := s.contentAdminActorLocked(actor, "cms.write")
	if permissionErr != nil {
		s.mu.RUnlock()
		return nil, permissionErr
	}
	feedbacks := make([]cms.Feedback, 0, len(s.feedbacks))
	for _, feedback := range s.feedbacks {
		if status != "" && feedback.Status != status {
			continue
		}
		feedbacks = append(feedbacks, copyValue(*feedback))
	}
	assets := make(map[string]media.Asset, len(s.assets))
	for _, asset := range s.assets {
		// StorageKey is intentionally excluded from JSON copies; the archive
		// needs it to read the attachment after releasing the service lock.
		assets[asset.URL] = *asset
	}
	s.mu.RUnlock()
	sort.SliceStable(feedbacks, func(i, j int) bool { return feedbacks[i].CreatedAt.After(feedbacks[j].CreatedAt) })

	buffer := bytes.NewBuffer(nil)
	archive := zip.NewWriter(buffer)
	defer archive.Close()
	manifestRows := make([][]string, 0, len(feedbacks)+1)
	manifestRows = append(manifestRows, []string{"feedbackId", "userId", "userName", "status", "contact", "createdAt", "content", "attachmentCount"})
	attachmentCount := 0
	for _, feedback := range feedbacks {
		folder := "feedback-" + safeArchiveName(feedback.ID)
		attached := 0
		for index, imageURL := range feedback.Images {
			asset, ok := assets[strings.TrimSpace(imageURL)]
			if !ok || asset.OwnerID != feedback.UserID || asset.Status == "rejected" || asset.Status == "deleted" || asset.StorageKey == "" || asset.Size < 0 || asset.Size > 20*1024*1024 {
				continue
			}
			body, err := s.readStorageKey(asset.StorageKey)
			if err != nil {
				return nil, apperr.Internal("读取反馈附件失败，请稍后重试")
			}
			if len(body) > 20*1024*1024 || asset.Size > 0 && int64(len(body)) != asset.Size {
				return nil, apperr.Internal("反馈附件大小不完整，请检查素材后重试")
			}
			name := fmt.Sprintf("%s/attachments/%02d-%s", folder, index+1, safeArchiveName(asset.Name))
			entry, err := archive.Create(name)
			if err != nil {
				_ = archive.Close()
				return nil, apperr.Internal("创建反馈附件归档失败")
			}
			if _, err := entry.Write(body); err != nil {
				_ = archive.Close()
				return nil, apperr.Internal("写入反馈附件归档失败")
			}
			attached++
			attachmentCount++
		}
		textEntry, err := archive.Create(folder + "/feedback.txt")
		if err != nil {
			_ = archive.Close()
			return nil, apperr.Internal("创建反馈说明失败")
		}
		details := fmt.Sprintf(
			"Feedback: %s\nUser: %s (%s)\nStatus: %s\nContact: %s\nCreated: %s\nAttachments: %d\n\n%s\n",
			feedback.ID, feedback.UserName, feedback.UserID, feedback.Status,
			feedback.Contact, feedback.CreatedAt.Format("2006-01-02T15:04:05Z07:00"), attached, feedback.Content,
		)
		if len(feedback.Replies) == 0 && feedback.Reply != "" {
			details += "\nReply: " + feedback.Reply + "\n"
		}
		for _, reply := range feedback.Replies {
			details += fmt.Sprintf("\nReply (%s, %s):\n%s\n", reply.CreatedAt.Format("2006-01-02T15:04:05Z07:00"), reply.ActorName, reply.Body)
		}
		if _, err := textEntry.Write([]byte(details)); err != nil {
			_ = archive.Close()
			return nil, apperr.Internal("写入反馈说明失败")
		}
		manifestRows = append(manifestRows, []string{
			feedback.ID, feedback.UserID, feedback.UserName, feedback.Status,
			feedback.Contact, feedback.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
			feedback.Content, fmt.Sprintf("%d", attached),
		})
	}
	manifest, err := archive.Create("feedback-index.csv")
	if err != nil {
		_ = archive.Close()
		return nil, apperr.Internal("创建反馈索引失败")
	}
	for _, row := range manifestRows[1:] {
		for i := range row {
			row[i] = csvLiteral(row[i])
		}
	}
	writer := csv.NewWriter(manifest)
	if err := writer.WriteAll(manifestRows); err != nil {
		_ = archive.Close()
		return nil, apperr.Internal("写入反馈索引失败")
	}
	if err := archive.Close(); err != nil {
		return nil, apperr.Internal("生成反馈附件归档失败")
	}

	s.mu.Lock()
	actor, permissionErr = s.contentAdminActorLocked(actor, "cms.write")
	if permissionErr != nil {
		s.mu.Unlock()
		return nil, permissionErr
	}
	s.auditLocked(actor, "admin.feedback.archive", "feedback", firstNonEmpty(status, "all"),
		fmt.Sprintf("归档反馈 %d 条、附件 %d 个", len(feedbacks), attachmentCount))
	s.markDirtyLocked()
	s.mu.Unlock()
	filename := "starpage-feedback-attachments.zip"
	if status != "" {
		filename = "starpage-feedback-" + status + ".zip"
	}
	return &FeedbackArchive{
		Body: buffer.Bytes(), Filename: filename, FeedbackCount: len(feedbacks), AttachmentCount: attachmentCount,
	}, nil
}

func safeArchiveName(value string) string {
	value = strings.TrimSpace(filepath.Base(value))
	if value == "" || value == "." || value == ".." {
		return "attachment"
	}
	replacer := strings.NewReplacer("/", "-", "\\", "-", ":", "-", "\x00", "")
	return replacer.Replace(value)
}
