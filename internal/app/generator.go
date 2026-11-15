package app

import (
	"crypto/sha256"
	"fmt"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
)

type storyResult struct {
	Story      string
	Synopsis   string
	Moral      string
	Characters []content.Character
	Shots      []content.Shot
}

var storyNames = []string{"小满", "阿澈", "米粒", "星禾", "南南", "小叶"}
var companionNames = []string{"纸鹤阿白", "小狐狸灯灯", "云朵团子", "风铃精灵铃铃", "旧书里的鲸鱼"}
var storyPlaces = []string{"云朵邮局", "会发光的森林", "月亮背面的小镇", "时间河边", "星星种子博物馆"}
var storyObjects = []string{"一封没有地址的信", "一只透明的玻璃瓶", "一把会唱歌的钥匙", "半张手绘地图", "装满天光的贝壳"}

func generateStory(prompt string, book *content.Book, style string) storyResult {
	theme := strings.TrimSpace(prompt)
	if theme == "" {
		theme = strings.TrimSpace(book.Theme)
	}
	if theme == "" {
		theme = "关于勇气与友谊的奇妙旅程"
	}
	sum := sha256.Sum256([]byte(theme + style + book.Genre + book.AgeRange))
	name := storyNames[int(sum[0])%len(storyNames)]
	companion := companionNames[int(sum[1])%len(companionNames)]
	place := storyPlaces[int(sum[2])%len(storyPlaces)]
	object := storyObjects[int(sum[3])%len(storyObjects)]
	audience := firstNonEmpty(book.AgeRange, "3-6岁")
	story := fmt.Sprintf(`在%s，住着一个总爱观察云朵的孩子，名叫%s。一天清晨，%s从窗外飘进来，落在%s的小桌上。它轻轻震动，像是在等待一个愿意出发的人。

%s决定沿着地图上若隐若现的金色小路，去往%s。路上，%s遇见了%s。这个小伙伴正因为弄丢了回家的方向而难过。%s没有催促，而是把自己的围巾分给对方一半，说：“我们先一起找到路，再各自回家。”

他们穿过会唱歌的芦苇，越过由彩虹搭成的小桥。每走一步，%s就会亮起一小块，照见一段被遗忘的记忆：有人第一次学会分享，有人在雨天得到一把伞，有人为迷路的小鸟留了一盏灯。

忽然，天空暗了下来，所有光点一起熄灭。%s想起出发前的犹豫，也想起朋友握住自己手时的温度。于是，%s把%s举到胸前，和%s一起唱起小时候听过的歌。歌声并不完美，却让黑暗里出现了无数颗小小的星。

原来，那封信没有地址，是因为它要送往每一个愿意帮助别人的地方。%s终于明白，真正的目的地不是一个地点，而是我们与别人彼此照亮的时刻。

黎明时，他们回到%s。%s把一路上收集的星光撒进花盆，花园里开出了会随风讲故事的种子。%s和%s约定，把这份光继续送给迷路的人。

这个故事送给%s的读者：世界也许很大，路也会偶尔变暗，但一份勇敢的善意，足以点亮下一段旅程。`, place, name, object, name, name, place, name, companion, name, object, name, name, object, companion, name, place, name, name, companion, audience)

	synopsis := fmt.Sprintf("%s为了送出一封没有地址的信，与%s一起穿过%s，在寻找目的地的过程中学会分享、陪伴和勇敢。", name, companion, place)
	moral := "真正的成长，不是独自抵达终点，而是愿意把光分给同行的人。"
	now := time.Now().UTC()
	characters := []content.Character{
		{
			ID:         idgen.New("chr"),
			Name:       name,
			Category:   "主角",
			Role:       "故事的观察者与行动者",
			Age:        "8岁",
			Gender:     "不限定",
			Appearance: "圆脸、明亮的眼睛，背着旧帆布小包，围巾一角缝着一颗小星星",
			Style:      style,
			Prompt:     "温柔勇敢的孩子，东方手绘故事角色，暖色光影，清晰轮廓",
			Status:     "ready",
			CreatedAt:  now,
		},
		{
			ID:         idgen.New("chr"),
			Name:       companion,
			Category:   "伙伴",
			Role:       "陪主人公完成旅程",
			Age:        "未知",
			Gender:     "不限定",
			Appearance: "小巧灵动，身上有会发光的纹路，情绪变化时纹路会改变颜色",
			Style:      style,
			Prompt:     "可爱的幻想伙伴，半透明光效，治愈童话插画风格",
			Status:     "ready",
			CreatedAt:  now,
		},
		{
			ID:         idgen.New("chr"),
			Name:       "守灯人",
			Category:   "配角",
			Role:       "在城市尽头守护最后一盏灯",
			Age:        "年长",
			Gender:     "不限定",
			Appearance: "披着深蓝斗篷，手持一盏旧提灯，笑容安静",
			Style:      style,
			Prompt:     "温和的守灯人，星光、旧提灯、蓝金色调，故事插画角色",
			Status:     "draft",
			CreatedAt:  now,
		},
	}

	acts := []string{"起", "承", "转", "合", "尾声"}
	descriptions := []string{
		fmt.Sprintf("%s收到神秘物件，决定踏上旅程。", name),
		fmt.Sprintf("%s在%s遇见需要帮助的%s。", name, place, companion),
		"两个伙伴穿过奇幻风景，光点揭示温暖记忆。",
		"黑暗降临，他们用歌声与信任重新点亮世界。",
		"他们回到家乡，把星光分享给更多人。",
	}
	shots := make([]content.Shot, 0, len(descriptions))
	for i, description := range descriptions {
		shots = append(shots, content.Shot{
			ID:          idgen.New("sht"),
			Index:       i + 1,
			Act:         acts[minInt(i, len(acts)-1)],
			Title:       fmt.Sprintf("镜头 %d · %s", i+1, []string{"信来了", "同行", "星光之路", "重新点亮", "种子花园"}[i]),
			Description: description,
			Narration:   truncateRunes(storyParagraph(story, i), 120),
			Visual:      fmt.Sprintf("%s，%s，%s风格，柔和光影，儿童故事跨页构图，无水印", place, object, style),
			Status:      "ready",
		})
	}
	return storyResult{
		Story:      story,
		Synopsis:   synopsis,
		Moral:      moral,
		Characters: characters,
		Shots:      shots,
	}
}

func generateStoryboard(story, theme, ageRange string) []content.Shot {
	paragraphs := splitStoryParagraphs(story)
	if len(paragraphs) == 0 {
		paragraphs = []string{fmt.Sprintf("在%s，一段新的旅程正在开始。", firstNonEmpty(theme, "星光小镇"))}
	}
	shotCount := len(paragraphs)
	if shotCount > 9 {
		shotCount = 9
	}
	if shotCount < 4 {
		shotCount = 4
	}
	acts := []string{"起", "承", "承", "转", "转", "合", "合", "尾声", "尾声"}
	shots := make([]content.Shot, 0, shotCount)
	for i := 0; i < shotCount; i++ {
		paragraph := paragraphs[i%len(paragraphs)]
		shots = append(shots, content.Shot{
			ID:          idgen.New("sht"),
			Index:       i + 1,
			Act:         acts[minInt(i, len(acts)-1)],
			Title:       fmt.Sprintf("分镜 %02d · %s", i+1, actTitle(i, shotCount)),
			Description: truncateRunes(paragraph, 100),
			Narration:   truncateRunes(paragraph, 120),
			Visual:      fmt.Sprintf("第 %d 个画面，围绕“%s”，面向%s读者，统一角色造型，电影感构图，柔和自然光", i+1, theme, ageRange),
			Status:      "ready",
		})
	}
	return shots
}

func generateChatReply(prompt string) string {
	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		return "可以告诉我你想创作的主题、年龄段和希望传达的情绪，我会帮你整理成可执行的故事方案。"
	}
	subject := truncateRunes(prompt, 40)
	return fmt.Sprintf(`关于“%s”，我建议先把创作拆成三个层次：

1. 情绪核心：故事真正打动人的不是事件本身，而是角色在事件中做出的选择。可以先确定一句“我希望读者读完感到____”。
2. 画面锚点：为故事设计一个反复出现的视觉符号，例如一盏灯、一封信或一颗种子。它会帮助读者记住情节，也让分镜更统一。
3. 节奏结构：开场用具体场景抓住注意力，中段让角色遭遇阻力，结尾让最初的符号以新的方式回到读者眼前。

可以直接使用的开场：
“那天清晨，%s悄悄出现在门口，像一件被风送来的礼物。”

如果你愿意，我还可以继续把它扩写成 6 页星页分镜，或生成角色设定。`, subject, choiceFromPrompt(prompt))
}

func splitStoryParagraphs(story string) []string {
	parts := strings.Split(strings.ReplaceAll(story, "\r\n", "\n"), "\n\n")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			result = append(result, part)
		}
	}
	return result
}

func storyParagraph(story string, index int) string {
	paragraphs := splitStoryParagraphs(story)
	if len(paragraphs) == 0 {
		return ""
	}
	return paragraphs[minInt(index, len(paragraphs)-1)]
}

func actTitle(index, total int) string {
	position := float64(index) / float64(maxInt(total-1, 1))
	switch {
	case position < 0.2:
		return "故事开始"
	case position < 0.45:
		return "进入旅程"
	case position < 0.7:
		return "遇到挑战"
	case position < 0.9:
		return "转折与选择"
	default:
		return "温暖收束"
	}
}

func choiceFromPrompt(prompt string) string {
	sum := sha256.Sum256([]byte(prompt))
	options := []string{"一封没有地址的信", "一颗会发光的种子", "一把旧钥匙", "一只纸鹤", "一小片月光"}
	return options[int(sum[0])%len(options)]
}

func minInt(first, second int) int {
	if first < second {
		return first
	}
	return second
}
