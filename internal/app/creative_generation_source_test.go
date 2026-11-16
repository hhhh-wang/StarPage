package app

import (
	"testing"

	"github.com/hhhh-wang/starpage/internal/ai"
)

func TestCreativeGenerationSourceIgnoresClientStampAndKeepsLegacyBoundary(t *testing.T) {
	service := creativeServiceFixture()
	input := ai.CreateJobInput{WorkID: "video-test", Capability: ai.CapVideo, Prompt: "原描述", Parameters: map[string]any{"stage": "script", "creativeSourceStamp": "client-forged", "_creativeSourceStamp": "client-forged-again"}}
	service.mu.Lock()
	stamp, err := service.captureCreativeGenerationSourceLocked("owner-test", input)
	if err != nil || len(stamp) != 64 {
		service.mu.Unlock()
		t.Fatal("真实服务端来源没有被捕获", err)
	}
	job := ai.Job{ID: "job-source", OwnerID: "owner-test", WorkID: "video-test", Capability: ai.CapVideo, CreativeSourceStamp: stamp, Input: map[string]any{"prompt": input.Prompt, "parameters": input.Parameters}}
	plan, err := service.prepareGenerationPlanLocked(job)
	service.mu.Unlock()
	if err != nil || plan.SourceStamp != stamp || job.CreativeSourceStamp == "client-forged" {
		t.Fatal("客户端同名字段被当作真实来源", err)
	}
	parameters := plan.Input["parameters"].(map[string]any)
	if _, exists := parameters["creativeSourceStamp"]; exists {
		t.Fatal("客户端同名服务器字段进入供应商参数")
	}
	if _, exists := parameters["_creativeSourceStamp"]; exists || input.Parameters["creativeSourceStamp"] != "client-forged" {
		t.Fatal("服务器参数过滤改变了原请求")
	}
	service.mu.Lock()
	service.videos["video-test"].Script = "开始前已保存的新脚本"
	_, err = service.prepareGenerationPlanLocked(job)
	legacy := job
	legacy.CreativeSourceStamp = ""
	legacyPlan, legacyErr := service.prepareGenerationPlanLocked(legacy)
	standalone, standaloneErr := service.captureCreativeGenerationSourceLocked("owner-test", ai.CreateJobInput{WorkID: "video-test", Capability: ai.CapVideo, Parameters: map[string]any{"stage": ""}})
	service.mu.Unlock()
	requireCreativeAppError(t, err, 409)
	if legacyErr != nil || legacyPlan == nil || legacy.CreativeSourceStamp != "" || standaloneErr != nil || standalone != "" {
		t.Fatal("旧空来源或独立视频工具被推导为历史排队绑定", legacyErr, standaloneErr)
	}
}
