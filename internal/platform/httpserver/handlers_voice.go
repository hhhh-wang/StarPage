package httpserver

import (
	"io"
	"net/http"
	"strconv"

	"github.com/hhhh-wang/starpage/internal/app"
	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

func (s *server) voiceClones(w http.ResponseWriter, r *http.Request) {
	library, err := s.service.VoiceClones(userID(r))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, library)
}

func (s *server) createVoiceClone(w http.ResponseWriter, r *http.Request) {
	// 授权、录音和幂等键随同一请求提交。单独上传到素材库的音频不可作为授权录音。
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		writeError(w, r, apperr.BadRequest("请录制 5 至 30 秒的本人声音，并确认声音授权"))
		return
	}
	defer r.MultipartForm.RemoveAll()
	form := r.MultipartForm
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, r, apperr.BadRequest("请先录制本人声音"))
		return
	}
	defer file.Close()
	if len(form.File) != 1 || len(form.File["file"]) != 1 || header.Header.Get("Content-Type") != "audio/wav" {
		writeError(w, r, apperr.BadRequest("仅接受本次录制的单个 WAV 文件"))
		return
	}
	for _, key := range []string{"expectedCost", "requestKey", "voiceName", "agreementVersion", "consent"} {
		if len(form.Value[key]) != 1 {
			writeError(w, r, apperr.BadRequest("请核对录音授权和积分确认信息"))
			return
		}
	}
	cost, err := strconv.ParseInt(r.PostForm.Get("expectedCost"), 10, 64)
	if err != nil || cost < 0 {
		writeError(w, r, apperr.BadRequest("请确认本次语音克隆所需积分"))
		return
	}
	recording, err := io.ReadAll(file)
	if err != nil {
		writeError(w, r, apperr.BadRequest("录音读取失败，请重新录制"))
		return
	}
	job, err := s.service.CreateVoiceClone(userID(r), app.VoiceCloneInput{
		RequestID: requestID(r), RequestKey: r.PostForm.Get("requestKey"),
		VoiceName: r.PostForm.Get("voiceName"), Consent: r.PostForm.Get("consent") == "true",
		AgreementVersion: r.PostForm.Get("agreementVersion"), ExpectedCost: cost, Recording: recording,
	})
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusAccepted, job)
}

func (s *server) revokeVoiceClone(w http.ResponseWriter, r *http.Request) {
	id, err := requirePathParam(r, "voiceID")
	if err != nil {
		writeError(w, r, err)
		return
	}
	if err := s.service.RevokeVoiceClone(actorFrom(r), id); err != nil {
		writeError(w, r, err)
		return
	}
	writeSuccess(w, r, http.StatusOK, map[string]bool{"revoked": true})
}
