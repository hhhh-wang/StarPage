package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/hhhh-wang/starpage/internal/admin"
	"github.com/hhhh-wang/starpage/internal/ai"
	"github.com/hhhh-wang/starpage/internal/billing"
	"github.com/hhhh-wang/starpage/internal/cards"
	"github.com/hhhh-wang/starpage/internal/cms"
	"github.com/hhhh-wang/starpage/internal/community"
	"github.com/hhhh-wang/starpage/internal/content"
	"github.com/hhhh-wang/starpage/internal/editor"
	"github.com/hhhh-wang/starpage/internal/education"
	"github.com/hhhh-wang/starpage/internal/identity"
	"github.com/hhhh-wang/starpage/internal/platform/idgen"
	"github.com/hhhh-wang/starpage/internal/video"
)

type seededStory struct {
	Title        string
	Illustration string
	Characters   []content.Character
	OwnerID      string
	Summary      string
	Style        string
	Tags         []string
	AgeRange     string
	SeriesID     string
	Narrations   []string
	Likes        int64
	Favorites    int64
	Views        int64
	PublishedAt  time.Time
}

func (s *Service) seed() {
	now := time.Now().UTC()

	demoID := s.seedUser("13800138000", "starpage123", "林小满", identity.RoleMember, 1280, now.AddDate(0, 0, -100))
	secondID := s.seedUser("13900139000", "starpage123", "周予安", identity.RoleUser, 320, now.AddDate(0, 0, -68))
	teacherID := s.seedUser("13600001111", "teacher123", "苏老师", identity.RoleTeacher, 500, now.AddDate(0, 0, -54))
	studentID := s.seedUser("13700002222", "student123", "陈星野", identity.RoleStudent, 180, now.AddDate(0, 0, -42))
	kidID := s.seedUser("13500003333", "kid12345", "小葡萄", identity.RoleStudent, 120, now.AddDate(0, 0, -30))
	s.users[kidID].Minor = true
	s.users[kidID].KidMode = true

	s.seedAdmin("admin", "StarPage@2026", "林深", "super_admin", "all", now.AddDate(-1, 0, 0))
	s.seedAdmin("adminops", "AdminOps@2026", "周管理", "admin_manager", "admin", now.AddDate(0, -4, 0))
	s.seedAdmin("reviewer", "Review@2026", "顾审核", "reviewer", "content", now.AddDate(0, -6, 0))
	s.seedAdmin("finance", "Finance@2026", "沈财务", "finance", "billing", now.AddDate(0, -5, 0))
	s.seedAdmin("operator", "Ops@2026", "唐运营", "operator", "operations", now.AddDate(0, -3, 0))
	s.seedAdmin("auditor", "Audit@2026", "闻审计", "auditor", "all-read", now.AddDate(0, -2, 0))

	org := &identity.Organization{
		ID:            idgen.New("org"),
		Name:          "星河实验小学",
		Code:          "XHXX",
		Contact:       "苏老师",
		Phone:         "13600001111",
		BrandColor:    "#2D6A4F",
		Status:        identity.StatusActive,
		QuotaPoints:   120000,
		UsedPoints:    23840,
		StorageQuota:  20480,
		PlanID:        "education",
		PlanName:      "教育版",
		PlanExpiresAt: timePtr(now.AddDate(1, 0, 0)),
		CreatedAt:     now.AddDate(-1, -2, 0),
	}
	s.organizations[org.ID] = org
	orgPassword := mustPasswordHash("Org@2026")
	orgAdmin := &identity.OrgAdmin{
		ID:             idgen.New("oadm"),
		OrganizationID: org.ID,
		Username:       "orgadmin",
		DisplayName:    "苏老师",
		Role:           "owner",
		Status:         identity.StatusActive,
		CreatedAt:      now.AddDate(-1, -2, 0),
	}
	s.orgAdmins[orgAdmin.ID] = orgAdmin
	s.orgCredentials[orgAdmin.ID] = credential{Hash: orgPassword}
	s.users[teacherID].OrganizationID = org.ID
	s.users[studentID].OrganizationID = org.ID
	s.users[kidID].OrganizationID = org.ID

	classOne := &education.ClassGroup{
		ID:             idgen.New("cls"),
		OrganizationID: org.ID,
		Name:           "三年级 · 星光班",
		Grade:          "三年级",
		TeacherID:      teacherID,
		TeacherName:    "苏老师",
		StudentCount:   28,
		CourseIDs:      []string{},
		CreatedAt:      now.AddDate(0, -5, 0),
	}
	classTwo := &education.ClassGroup{
		ID:             idgen.New("cls"),
		OrganizationID: org.ID,
		Name:           "四年级 · 云朵班",
		Grade:          "四年级",
		TeacherID:      teacherID,
		TeacherName:    "苏老师",
		StudentCount:   31,
		CourseIDs:      []string{},
		CreatedAt:      now.AddDate(0, -4, 0),
	}
	s.classes[classOne.ID] = classOne
	s.classes[classTwo.ID] = classTwo
	member := &identity.OrgMember{
		ID:             idgen.New("mem"),
		OrganizationID: org.ID,
		UserID:         teacherID,
		Role:           identity.RoleTeacher,
		Status:         identity.StatusActive,
		ClassIDs:       []string{classOne.ID, classTwo.ID},
		CreatedAt:      now.AddDate(0, -5, 0),
	}
	s.orgMembers[member.ID] = member
	member = &identity.OrgMember{
		ID:             idgen.New("mem"),
		OrganizationID: org.ID,
		UserID:         studentID,
		Role:           identity.RoleStudent,
		Status:         identity.StatusActive,
		ClassIDs:       []string{classOne.ID},
		CreatedAt:      now.AddDate(0, -4, 0),
	}
	s.orgMembers[member.ID] = member
	member = &identity.OrgMember{
		ID:             idgen.New("mem"),
		OrganizationID: org.ID,
		UserID:         kidID,
		Role:           identity.RoleStudent,
		Status:         identity.StatusActive,
		ClassIDs:       []string{classTwo.ID},
		CreatedAt:      now.AddDate(0, -2, 0),
	}
	s.orgMembers[member.ID] = member

	s.seedPlans()
	s.seedPricing()
	s.seedTools()
	s.seedCardThemes()
	s.seedPrintProducts()
	s.seedCreativeCatalog()
	s.seedProviders()
	s.seedFeatureFlags(now)
	s.seedAccounts(demoID, secondID, teacherID, studentID, kidID)

	series := &content.Series{
		ID:          idgen.New("ser"),
		OwnerID:     demoID,
		Title:       "星星邮局",
		Description: "把那些没能说出口的话，交给一封会发光的信。",
		Tags:        []string{"奇幻", "友谊", "成长"},
		Status:      content.StatusPublished,
		CreatedAt:   now.AddDate(0, -7, 0),
		UpdatedAt:   now.AddDate(0, -1, 0),
	}
	series.CoverURL = s.seedIllustration("series", demoID)
	s.series[series.ID] = series

	stories := []seededStory{
		{
			Title:        "月亮邮递员",
			Illustration: "postman",
			Characters: []content.Character{
				{Name: "小满", Category: "主角", Role: "帮人传递思念的小邮递员", Age: "7岁", Appearance: "齐耳短发、红色发夹、明黄色外套、红雨靴和斜挎邮包"},
				{Name: "纸鹤阿白", Category: "伙伴", Role: "陪小满寻找没有写明的地址", Age: "未知", Appearance: "白纸折成的纸鹤，翼尖映着暖金色的星光"},
				{Name: "守灯人", Category: "配角", Role: "照看入夜后开门的云朵邮局", Age: "年长", Appearance: "深蓝斗篷，手提金色的旧灯，笑容安静"},
			},
			OwnerID:     demoID,
			Summary:     "一封没有地址的信，带着小满穿过云朵邮局，寻找那个最需要被听见的人。",
			Style:       "柔光手绘",
			Tags:        []string{"奇幻", "友谊", "成长", "儿童"},
			AgeRange:    "3-6岁",
			SeriesID:    series.ID,
			Likes:       268,
			Favorites:   142,
			Views:       2318,
			PublishedAt: now.AddDate(0, 0, -3),
			Narrations: []string{
				"月亮升起来的时候，云朵邮局才真正开始营业。",
				"小满在窗台上发现一封银色的信。信封上没有地址，只有一颗安静发光的星。",
				"她跟着星光来到云朵邮局。守灯人说，这封信要送到一个正在等待被听见的人手里。",
				"小满和纸鹤阿白穿过彩虹桥。每走一步，信就亮一点，像在回应远处的某个人。",
				"风把最后一点星光送到一座安静的小屋。那里，一个孩子正抱着窗台等妈妈回家。",
				"信被轻轻展开。里面只有一句话：你抬头的时候，我也在同一片月光下想你。",
				"小满终于明白，有些地址不需要写在信封上。想念会带它找到目的地。",
				"从那天起，云朵邮局多了一位小邮递员。她专门送那些没有写地址的信。",
			},
		},
		{
			Title:        "会飞的种子",
			Illustration: "sprout",
			Characters: []content.Character{
				{Name: "阿澈", Category: "主角", Role: "给种子寻找新家的孩子", Age: "7岁", Appearance: "蓬松的黑色短发、橘色条纹上衣、蓝绿色背带裤、黄色小挎包"},
				{Name: "种子", Category: "伙伴", Role: "随风来到城市的蒲公英种子", Age: "未知", Appearance: "细白的绒伞下吊着一颗小小的金色种子"},
			},
			OwnerID:     demoID,
			Summary:     "当风把最后一颗种子吹向城市，阿澈决定为它寻找一块能生长的地方。",
			Style:       "东方手绘",
			Tags:        []string{"自然", "勇气", "城市", "成长"},
			AgeRange:    "5-8岁",
			Likes:       186,
			Favorites:   96,
			Views:       1652,
			PublishedAt: now.AddDate(0, 0, -12),
			Narrations: []string{
				"城市里楼很高，高到风都要绕着走。",
				"一颗种子落在阿澈的鞋边。它说，风向错了，我回不了家。",
				"阿澈把它放进玻璃瓶，穿过车流、天台和一条被遗忘的旧铁轨。",
				"他们在屋顶上发现一小块泥土，旁边长着一棵倔强的小草。",
				"下雨的夜晚，阿澈守着种子。种子说，其实我不是想回家，我是想有人陪我长大。",
				"春天来临时，屋顶开出一朵透明的花。整座城市的风都慢了下来。",
				"后来，孩子们叫这里“天空花园”。每一颗迷路的种子，都在这里找到了方向。",
			},
		},
		{
			Title:        "云朵修理铺",
			Illustration: "clouds",
			Characters: []content.Character{
				{Name: "小修", Category: "主角", Role: "学习缝补云朵的学徒", Age: "7岁", Appearance: "高高的发髻、圆框眼镜、黄色上衣和青色背带裙，怀抱红线轴"},
				{Name: "小乌云", Category: "伙伴", Role: "学习第一次下雨的云", Age: "未知", Appearance: "蓬松的炭灰色小云，害羞的表情，身下挂着一滴雨水"},
			},
			OwnerID:     secondID,
			Summary:     "坏掉的云会被送到哪里？在天空尽头，有一家只在雨天营业的修理铺。",
			Style:       "水彩幻想",
			Tags:        []string{"奇幻", "想象", "友谊"},
			AgeRange:    "6-10岁",
			Likes:       94,
			Favorites:   51,
			Views:       887,
			PublishedAt: now.AddDate(0, 0, -20),
			Narrations: []string{
				"天空尽头有一家修理铺。它只在雨天营业，门口挂着一朵旧云。",
				"小修是铺子里最小的学徒。她的工作是给云缝上软乎乎的边缘。",
				"一天，一朵很小的乌云躲进铺子。它不敢下雨，因为怕吓到别人。",
				"小修带着它去看雨落进池塘、洗干净树叶、叫醒沉睡的种子。",
				"乌云终于鼓起勇气。第一滴雨落下时，世界发出轻轻的掌声。",
				"它变成一场温柔的小雨，把整座山谷洗得发亮。",
				"小修在修理册上写下：有些东西不是坏了，只是还没有找到自己该做的事。",
			},
		},
		{
			Title:        "风从哪里来",
			Illustration: "wind",
			Characters: []content.Character{
				{Name: "小叶", Category: "主角", Role: "跟着风的方向出发的孩子", Age: "6岁", Appearance: "短发扎成两个小辫，红格子连衣裙和靛蓝色小背包"},
				{Name: "风铃", Category: "伙伴", Role: "每天清晨叫醒小叶", Age: "未知", Appearance: "浅蓝色的圆玻璃风铃，下垂一条饰有金色太阳的蓝飘带"},
				{Name: "外婆", Category: "配角", Role: "在小院里等小叶回家", Age: "年长", Appearance: "银灰色头发，抱着一床蓝色床单，笑容亲切"},
			},
			OwnerID:     demoID,
			Summary:     "风铃响起的每个清晨，小叶都会沿着风的脚印，寻找它出发的地方。",
			Style:       "剪影拼贴",
			Tags:        []string{"自然", "探索", "诗意", "儿童"},
			AgeRange:    "3-6岁",
			Likes:       132,
			Favorites:   77,
			Views:       1142,
			PublishedAt: now.AddDate(0, 0, -38),
			Narrations: []string{
				"每天清晨，窗边的风铃都会先叫醒小叶，再叫醒太阳。",
				"风没有脚印，却会把蒲公英、纸飞机和笑声带到很远的地方。",
				"小叶背上小包，决定跟着一条蓝色的风出发。",
				"风越过麦田，学过稻草人的姿势；又钻进海浪，把盐味带给山坡。",
				"最后，风停在一座小院门口。外婆正晾着一条蓝色的床单。",
				"原来，风走那么远，是为了把远方的孩子带回一个熟悉的梦里。",
				"小叶在外婆怀里睡着了。风铃轻轻响，像是在说：晚安。",
			},
		},
		{
			Title:        "操场上的最后一颗星星",
			Illustration: "return-star",
			Characters: []content.Character{
				{Name: "陈星野", Category: "主角", Role: "和科学小组一起送星星回家", Age: "8岁", Appearance: "短黑发、姜黄色连帽外套、深蓝色短裤和红色双肩书包"},
				{Name: "小星星", Category: "伙伴", Role: "迷路后落在操场的星星", Age: "未知", Appearance: "一颗发出柠檬黄色微光的五角星，只有小猫那么大"},
			},
			OwnerID:     studentID,
			Summary:     "流星落进学校操场的那晚，陈星野和同学们决定把它送回天空。",
			Style:       "暖色手绘",
			Tags:        []string{"校园", "友谊", "科学", "儿童"},
			AgeRange:    "6-10岁",
			Likes:       36,
			Favorites:   18,
			Views:       214,
			PublishedAt: now.AddDate(0, 0, -6),
			Narrations: []string{
				"放学后的操场很安静，只有篮球架下还亮着一小团光。",
				"陈星野走近才发现，那是一颗从天上掉下来的星星。",
				"星星说，它迷路了，也害怕自己再也回不了家。",
				"科学小组翻遍图书角，决定用镜子和月光做一架小小的发射台。",
				"全班同学把各自的愿望写进纸飞机，托着星星一起飞向夜空。",
				"第二天，操场恢复了原样。只有图书角的借阅卡上，多了一行来自星星的谢谢。",
			},
		},
	}
	for _, story := range stories {
		s.seedStory(story)
		if story.SeriesID == series.ID {
			series.WorkCount++
		}
	}

	s.seedDraft(demoID, "star-lights", "星星收集计划", "收集每一条放学路上的光，做成一盏能照亮夜晚的灯。", "纸上拼贴", 3, now.AddDate(0, 0, -1))
	s.seedDraft(demoID, "fox-shop", "小狐狸的雨天商店", "雨天才会出现的商店，售卖晴朗、勇气和一点点好运气。", "暖色手绘", 2, now.AddDate(0, 0, -5))
	s.seedDraft(secondID, "glass-sea", "玻璃海来信", "住在海边灯塔里的少年，收到了来自十年后的信。", "清透水彩", 2, now.AddDate(0, 0, -2))
	s.seedVideo(demoID, now)
	if _, err := s.createCardSetMemory(demoID, cards.CreateSetInput{
		ThemeID:     "cth-shanhai",
		Name:        "山海异兽录 · 星火套组",
		Description: "十二张以山海异兽与守夜人为核心的原创探索卡组。",
		CardCount:   12,
		Mode:        "preset",
	}, s.seedIllustration("starfire", demoID)); err != nil {
		s.logger.Warn("示例卡组创建失败", "error", err)
	}

	s.seedPendingReview(secondID, now)
	s.seedBillingHistory(demoID, secondID, now)
	s.seedCMS(now)
	s.seedEducation(org.ID, teacherID, classOne.ID, now)
	s.seedCommunity(secondID, now)
	s.seedJobs(demoID, secondID, now)
	s.seedNotifications(demoID, now)
	s.seedUserEvents([]string{demoID, secondID, teacherID, studentID, kidID}, now)
	s.seedTags(now)
	s.seedAudits(now)
}

func (s *Service) seedUserEvents(userIDs []string, now time.Time) {
	kinds := []string{"login", "read", "generate", "publish", "pay"}
	for userIndex, userID := range userIDs {
		for day := 0; day < 7; day += 2 {
			event := &admin.UserEvent{
				ID: idgen.New("evt"), UserID: userID, Kind: kinds[(userIndex+day)%len(kinds)],
				Source: "seed", OccurredAt: now.AddDate(0, 0, -day).Add(time.Duration(userIndex) * time.Hour),
			}
			s.userEvents = append(s.userEvents, event)
		}
	}
}

func (s *Service) seedVideo(ownerID string, now time.Time) {
	owner := s.users[ownerID]
	if owner == nil {
		return
	}
	workID := idgen.New("wrk")
	title := "屋顶上的星星种子"
	theme := "一颗会发光的种子乘着风穿过城市，最后落在屋顶花园"
	cover := s.seedIllustration("rooftop-1", ownerID)
	work := &content.Work{
		ID:        workID,
		OwnerID:   ownerID,
		OwnerName: owner.Nickname,
		Type:      content.WorkTypeVideo,
		Title:     title,
		Subtitle:  "一支关于陪伴与生长的原创短片",
		CoverURL:  cover,
		Style:     "柔光手绘",
		Ratio:     content.RatioLandscape,
		Language:  "zh-CN",
		AgeRange:  "6-10岁",
		Tags:      []string{"成长", "城市", "自然"},
		Status:    content.StatusDraft,
		PageCount: 5,
		CreatedAt: now.AddDate(0, 0, -2),
		UpdatedAt: now.Add(-45 * time.Minute),
	}
	s.works[workID] = work
	narrations := []string{
		"城市的风总在屋顶拐弯，像在寻找一个愿意停下来的人。",
		"阿澈捡到一颗会发光的种子。它说，自己已经飞了很久。",
		"他们把旧花盆搬到屋顶，把一小片被遗忘的泥土留给它。",
		"下雨的夜晚，种子第一次长出叶子。阿澈守着它，直到天亮。",
		"春天来临时，整座城市的风都慢了下来，因为屋顶开出了一颗小小的星。",
	}
	shots := make([]video.Shot, 0, len(narrations))
	for index, narration := range narrations {
		visual := fmt.Sprintf("%s，%s，第 %d 个镜头，城市屋顶花园，电影感光线，柔光手绘，16:9", theme, narration, index+1)
		imageURL := cover
		if index > 0 {
			imageURL = s.seedIllustration(fmt.Sprintf("rooftop-%d", index+1), ownerID)
		}
		shots = append(shots, video.Shot{
			ID:                 idgen.New("vsh"),
			Index:              index + 1,
			Title:              fmt.Sprintf("镜头 %02d", index+1),
			Narration:          narration,
			Visual:             visual,
			Prompt:             visual,
			ImageURL:           imageURL,
			Duration:           4,
			Transition:         video.TransitionFade,
			TransitionDuration: video.DefaultTransitionDuration,
			Subtitle:           truncateRunes(narration, 54),
			Status:             video.ShotReady,
		})
	}
	acceptedAt := work.CreatedAt.Add(30 * time.Minute)
	s.videos[workID] = &video.Project{
		WorkID:              workID,
		OwnerID:             ownerID,
		Step:                video.StepPreview,
		Theme:               theme,
		Genre:               "成长故事",
		Script:              strings.Join(narrations, "\n\n"),
		Summary:             "一颗迷路的种子落在城市屋顶，和一个孩子一起等来了春天。",
		Moral:               "有些成长，需要有人安静地陪在旁边。",
		Style:               work.Style,
		Ratio:               work.Ratio,
		Duration:            float64(len(shots)) * 4,
		Voice:               "star-gentle",
		MusicID:             "music-starlight",
		MusicTitle:          "穿过星光的信",
		SubtitleStyle:       "candy",
		SubtitleFontSize:    42,
		SubtitlePosition:    "bottom",
		CoverTitle:          title,
		CoverSubtitle:       "城市屋顶上的一颗小星星",
		CoverURL:            cover,
		AgreementVersion:    identity.AgreementVersion,
		AgreementAcceptedAt: &acceptedAt,
		Shots:               shots,
		CreatedAt:           work.CreatedAt,
		UpdatedAt:           work.UpdatedAt,
	}
}

func (s *Service) seedUser(phone, password, nickname, role string, points int64, createdAt time.Time) string {
	passwordHash := mustPasswordHash(password)
	user := &identity.User{
		ID:                       idgen.New("usr"),
		Phone:                    phone,
		Nickname:                 nickname,
		Role:                     role,
		Status:                   identity.StatusActive,
		AgreementVersion:         identity.AgreementVersion,
		AgreementAcceptedAt:      timePtr(createdAt.Add(5 * time.Minute)),
		CreatedAt:                createdAt,
		UpdatedAt:                createdAt.Add(2 * time.Hour),
		LastLoginAt:              timePtr(createdAt.Add(24 * time.Hour)),
		InviteCode:               "STAR" + strings.ToUpper(userSuffix(len(s.users))),
		PreferredContentLanguage: "zh-CN",
	}
	s.users[user.ID] = user
	s.userCredentials[user.ID] = credential{Hash: passwordHash}
	s.accounts[user.ID] = &billing.Account{
		UserID:         user.ID,
		Balance:        points,
		LifetimeEarned: points + 120,
		LifetimeSpent:  120,
		UpdatedAt:      createdAt.Add(24 * time.Hour),
	}
	s.appendLedgerLocked(billing.LedgerEntry{
		UserID:       user.ID,
		Type:         billing.LedgerGrant,
		Amount:       points + 120,
		BalanceAfter: points + 120,
		Scene:        "创作能量包",
		Note:         "展示账户初始积分",
		CreatedAt:    createdAt.Add(time.Hour),
	})
	s.appendLedgerLocked(billing.LedgerEntry{
		UserID:       user.ID,
		Type:         billing.LedgerReserve,
		Amount:       -120,
		BalanceAfter: points,
		HeldAfter:    0,
		Scene:        "历史创作生成",
		Note:         "生成任务预扣",
		CreatedAt:    createdAt.Add(2 * time.Hour),
	})
	s.appendLedgerLocked(billing.LedgerEntry{
		UserID:       user.ID,
		Type:         billing.LedgerSettle,
		Amount:       0,
		BalanceAfter: points,
		HeldAfter:    0,
		Scene:        "生成任务结算",
		Note:         "预扣积分已结算",
		CreatedAt:    createdAt.Add(2*time.Hour + time.Minute),
	})
	return user.ID
}

func (s *Service) seedAdmin(username, password, displayName, role, dataScope string, createdAt time.Time) {
	if role == "super_admin" && s.cfg.BootstrapAdminPassword != "" {
		password = s.cfg.BootstrapAdminPassword
	}
	adminUser := &identity.Admin{
		ID:             idgen.New("adm"),
		Username:       username,
		DisplayName:    displayName,
		Role:           role,
		Status:         identity.StatusActive,
		TwoFactor:      true,
		TwoFactorMode:  "enrollment",
		CreatedAt:      createdAt,
		Permissions:    identity.AdminPermissions(role),
		AllowDataScope: dataScope,
	}
	s.admins[adminUser.ID] = adminUser
	s.adminMFAFactors[adminUser.ID] = identity.AdminMFAFactor{AdminID: adminUser.ID, LastCounter: -1, Required: true, UpdatedAt: createdAt}
	s.adminCredentials[adminUser.ID] = credential{Hash: mustPasswordHash(password)}
}

func (s *Service) seedPlans() {
	enjoyPoints, omniPoints := int64(1200), int64(3600)
	plans := []billing.Plan{
		{
			ID: "free", Name: "免费版", Tagline: "先从一个故事开始", Period: "永久", Level: 0,
			Benefits: []string{"每周 80 体验积分", "单本最多 12 页", "基础模型与画风", "社区阅读与收藏", "带星页水印导出"},
			Enabled:  true,
		},
		{
			ID: "experience", Name: "体验版", Tagline: "给第一次认真创作", PriceCents: 0, OriginalPriceCents: 1900,
			Period: "7 天", Level: 1, Badge: "新用户试用",
			Benefits: []string{"300 创作积分", "单本最多 30 页", "高清场景生成", "标准音色库", "导出无水印"},
			Enabled:  true,
		},
		{
			ID: "enjoy", Name: "畅享版", Tagline: "把灵感变成完整作品", PriceCents: 3900, OriginalPriceCents: 5900,
			Period: "月", Level: 2, MonthlyPoints: &enjoyPoints, Highlight: true, Badge: "最受欢迎",
			Benefits: []string{fmt.Sprintf("每月 %d 积分", enjoyPoints), "单本最多 80 页", "高级模型与全部画风", "完整音色和背景音乐", "PDF / PNG / PPT 导出", "商业使用授权"},
			Enabled:  true,
		},
		{
			ID: "omni", Name: "全能版", Tagline: "为专业创作者准备", PriceCents: 7900, OriginalPriceCents: 9900,
			Period: "月", Level: 3, MonthlyPoints: &omniPoints,
			Benefits: []string{fmt.Sprintf("每月 %d 积分", omniPoints), "单本最多 200 页", "角色一致性与批量生成", "4K 动画与高级导出", "剪映草稿和骑马钉", "优先队列与专属支持"},
			Enabled:  true,
		},
		{
			ID: "education", Name: "教育版", Tagline: "让每个班级都有自己的故事", PriceCents: 0, Period: "按年", Level: 4,
			Benefits: []string{"学校/机构独立空间", "教师与学生子账号", "年度积分池与配额分配", "课程和作业管理", "学情看板与批量导出", "未成年人保护策略"},
			Enabled:  true,
		},
	}
	for _, plan := range plans {
		planCopy := plan
		s.plans[plan.ID] = &planCopy
	}
}

func (s *Service) seedPricing() {
	rules := []billing.PricingRule{
		{Capability: ai.CapStory, Name: "AI 故事生成", Points: 2, MemberPoints: 1, Unit: "次"},
		{Capability: ai.CapStoryboard, Name: "AI 智能分镜", Points: 1, MemberPoints: 1, Unit: "次"},
		{Capability: ai.CapImage, Name: "AI 文生图", Points: 2, MemberPoints: 1, Unit: "张"},
		{Capability: ai.CapPageImage, Name: "AI 场景生图", Points: 5, MemberPoints: 3, Unit: "页"},
		{Capability: ai.CapCharacter, Name: "AI 角色形象", Points: 3, MemberPoints: 2, Unit: "个"},
		{Capability: ai.CapText, Name: "AI 文生文", Points: 2, MemberPoints: 1, Unit: "轮"},
		{Capability: ai.CapImageEdit, Name: "AI 图片编辑", Points: 4, MemberPoints: 3, Unit: "张"},
		{Capability: ai.CapVideo, Name: "AI 视频", Points: 20, MemberPoints: 15, Unit: "条"},
		{Capability: ai.CapTTS, Name: "AI 旁白配音", Points: 1, MemberPoints: 1, Unit: "页"},
		{Capability: ai.CapCard, Name: "AI 卡牌主图", Points: 5, MemberPoints: 4, Unit: "张"},
		{Capability: ai.CapExport, Name: "作品导出", Points: 2, MemberPoints: 1, Unit: "次"},
		{Capability: ai.CapModeration, Name: "内容审核", Points: 0, MemberPoints: 0, Unit: "次"},
	}
	for _, rule := range rules {
		s.pricing[rule.Capability] = rule
	}
}

func (s *Service) seedCardThemes() {
	now := time.Now().UTC()
	definitions := []cards.Theme{
		{
			ID: "cth-shanhai", Name: "山海异兽录", Faction: "山海",
			Description: "以东方山海经意象为灵感的幻想卡牌世界。",
			Color:       "#8A5A44", Tags: []string{"东方", "神话", "冒险"},
			Prompt: "东方山海异兽，古籍木刻与现代幻想插画融合，厚重纹理，朱砂与石青配色",
		},
		{
			ID: "cth-starpost", Name: "星际邮差", Faction: "星际",
			Description: "在星球之间送信的邮差，与他们的伙伴。",
			Color:       "#1F4E79", Tags: []string{"科幻", "友谊", "探索"},
			Prompt: "星际邮差与漂浮信箱，复古未来主义，深蓝星云与暖金灯光，电影感构图",
		},
		{
			ID: "cth-forest", Name: "森林守夜人", Faction: "森林",
			Description: "月光下守护森林的精灵与古老生物。",
			Color:       "#2D6A4F", Tags: []string{"自然", "奇幻", "治愈"},
			Prompt: "月光森林守护者，苔藓、萤火与古树，柔和轮廓，东方水彩与童话光影",
		},
	}
	for _, definition := range definitions {
		theme := definition
		theme.Version = 1
		theme.Enabled = true
		theme.CreatedAt = now.AddDate(0, -4, 0)
		theme.UpdatedAt = theme.CreatedAt
		if s.cardThemes[theme.ID] != nil {
			continue
		}
		theme.CoverURL = s.seedIllustration(theme.ID)
		s.cardThemes[theme.ID] = &theme
		s.recordCardThemeVersionLocked(&theme)
	}
}

func (s *Service) seedTools() {
	tools := []ai.ToolDefinition{
		{Key: "chat", Name: "文生文对话", Description: "陪你构思故事、润色文案和拆解分镜。", Category: "文本", Capability: ai.CapText, Points: 2, MemberPoints: 1, Accent: "#6D47F5", Inputs: []string{"prompt"}, Enabled: true},
		{Key: "text-to-image", Name: "文生图", Description: "把一句话变成一张有情绪的画面。", Category: "图像", Capability: ai.CapImage, Points: 2, MemberPoints: 1, Ratio: "4:3", Accent: "#E07A5F", Inputs: []string{"prompt", "ratio", "style"}, Enabled: true},
		{Key: "image-to-image", Name: "图生图", Description: "保留参考图气质，探索新的构图与画风。", Category: "图像", Capability: ai.CapImageEdit, Points: 4, MemberPoints: 3, Accent: "#3D88A3", Inputs: []string{"image", "prompt", "style"}, Enabled: true},
		{Key: "ai-video", Name: "AI 视频", Description: "从描述生成镜头画面、时长与转场。", Category: "视频", Capability: ai.CapVideo, Points: 20, MemberPoints: 15, Ratio: "16:9", Accent: "#1F5D68", Inputs: []string{"prompt", "ratio", "duration"}, Enabled: true},
		{Key: "doodle", Name: "AI 涂鸦", Description: "画下线条，让 AI 补完颜色、光影和场景。", Category: "图像", Capability: ai.CapImageEdit, Points: 4, MemberPoints: 3, Accent: "#D68C45", Inputs: []string{"image", "prompt"}, Enabled: true},
		{Key: "eraser", Name: "AI 消除", Description: "圈出画面中的干扰，智能填补背景。", Category: "图像", Capability: ai.CapImageEdit, Points: 4, MemberPoints: 3, Accent: "#8A5A44", Inputs: []string{"image", "mask"}, Enabled: true},
		{Key: "inpaint", Name: "AI 重绘", Description: "局部重绘人物、道具或背景。", Category: "图像", Capability: ai.CapImageEdit, Points: 4, MemberPoints: 3, Accent: "#9B5DE5", Inputs: []string{"image", "prompt", "mask"}, Enabled: true},
		{Key: "outpaint", Name: "AI 扩图", Description: "自由扩展画布，补全更大的世界。", Category: "图像", Capability: ai.CapImageEdit, Points: 3, MemberPoints: 2, Accent: "#00A896", Inputs: []string{"image", "ratio"}, Enabled: true},
		{Key: "cutout", Name: "AI 抠图", Description: "自动识别人物与物体，保留自然边缘。", Category: "图像", Capability: ai.CapImageEdit, Points: 5, MemberPoints: 3, Accent: "#457B9D", Inputs: []string{"image"}, Enabled: true},
		{Key: "background", Name: "背景替换", Description: "用描述替换背景，保留主体光影。", Category: "图像", Capability: ai.CapImageEdit, Points: 4, MemberPoints: 3, Accent: "#E76F51", Inputs: []string{"image", "prompt", "style"}, Enabled: true},
		{Key: "voice-clone", Name: "语音克隆", Description: "经授权创建专属音色，用于星页旁白。", Category: "音频", Capability: ai.CapTTS, Points: 6, MemberPoints: 4, Accent: "#B56576", Inputs: []string{"audio", "consent"}, Enabled: true},
		{Key: "tts", Name: "语音合成", Description: "把旁白变成自然、温柔的朗读。", Category: "音频", Capability: ai.CapTTS, Points: 1, MemberPoints: 1, Accent: "#6D597A", Inputs: []string{"text", "voice", "speed"}, Enabled: true},
		{Key: "prompt-translate", Name: "提示词翻译", Description: "把中文场景描述转成结构化图像提示词。", Category: "文本", Capability: ai.CapText, Points: 1, MemberPoints: 1, Accent: "#577590", Inputs: []string{"prompt"}, Enabled: true},
	}
	for _, tool := range tools {
		s.tools[tool.Key] = tool
	}
	preset := &ai.Preset{
		ID:          idgen.New("pre"),
		Name:        "月光下的温柔星页",
		Description: "低饱和蓝紫色、柔光、纸纤维质感。",
		Prompt:      "月光、云朵、温柔的孩子、纸纤维质感、低饱和蓝紫配色、诗意的儿童故事插画",
		Official:    true,
		ToolKey:     "text-to-image",
		CreatedAt:   time.Now().UTC().AddDate(0, -2, 0),
	}
	s.presets[preset.ID] = preset
	preset = &ai.Preset{
		ID: idgen.New("pre"), Name: "雨夜城市插画",
		Description: "湿润街道、暖色橱窗、电影感光影。",
		Prompt:      "雨夜城市、湿润街道、暖色橱窗、电影感光影、儿童故事插画",
		Official:    true, ToolKey: "text-to-image", CreatedAt: time.Now().UTC().AddDate(0, -1, 0),
	}
	s.presets[preset.ID] = preset
	preset = &ai.Preset{
		ID: idgen.New("pre"), Name: "温暖故事旁白",
		Description: "适合睡前故事的温柔旁白。",
		Prompt:      "月亮升起来的时候，云朵邮局才真正开始营业。",
		Official:    true, ToolKey: "tts", CreatedAt: time.Now().UTC().AddDate(0, 0, -18),
	}
	s.presets[preset.ID] = preset
}

func (s *Service) seedProviders() {
	now := time.Now().UTC()
	providers := []ai.Provider{
		{ID: "starpage-text", Name: "星页文本网关", Kind: "text", BaseURL: "gateway://text", KeyConfigured: true, Status: "healthy", Priority: 1, Capacity: 80, Models: []string{"starpage-story-v1", "starpage-chat-v2"}, LastCheckedAt: now},
		{ID: "starpage-image", Name: "星页图像网关", Kind: "image", BaseURL: "gateway://image", KeyConfigured: true, Status: "healthy", Priority: 1, Capacity: 60, Models: []string{"starpage-illustration-v2", "starpage-edit-v1"}, LastCheckedAt: now},
		{ID: "starpage-video", Name: "星页视频网关", Kind: "video", BaseURL: "gateway://video", KeyConfigured: true, Status: "degraded", Priority: 2, Capacity: 20, Models: []string{"starpage-motion-v1"}, LastCheckedAt: now.Add(-12 * time.Minute)},
		{ID: ai.SpeechProviderID, Name: "星页音频网关", Kind: "audio", BaseURL: "gateway://audio", KeyConfigured: true, Status: "healthy", Priority: 1, Capacity: 40, Models: []string{"starpage-narration-v1"}, LastCheckedAt: now},
	}
	for _, provider := range providers {
		item := provider
		s.providers[item.ID] = &item
	}
	models := []ai.ModelInfo{
		{ID: "starpage-story-v1", ProviderID: "starpage-text", Name: "星页故事 1.0", Capabilities: []string{ai.CapStory, ai.CapStoryboard}, Enabled: true, Weight: 80, UpstreamCostMicros: 800000},
		{ID: "starpage-chat-v2", ProviderID: "starpage-text", Name: "星页对话 2.0", Capabilities: []string{ai.CapText}, Enabled: true, Weight: 100, UpstreamCostMicros: 200000},
		{ID: "starpage-illustration-v2", ProviderID: "starpage-image", Name: "星页插画 2.0", Capabilities: []string{ai.CapImage, ai.CapPageImage, ai.CapCharacter}, Enabled: true, Weight: 90, UpstreamCostMicros: 1500000},
		{ID: "starpage-edit-v1", ProviderID: "starpage-image", Name: "星页图像编辑 1.0", Capabilities: []string{ai.CapImageEdit}, Enabled: true, Weight: 70, UpstreamCostMicros: 900000},
		{ID: "starpage-motion-v1", ProviderID: "starpage-video", Name: "星页动态 1.0", Capabilities: []string{ai.CapVideo}, Enabled: true, Weight: 50, UpstreamCostMicros: 8000000},
		{ID: "starpage-narration-v1", ProviderID: ai.SpeechProviderID, Name: "星页旁白 1.0", Capabilities: []string{ai.CapTTS}, Enabled: true, Weight: 90, UpstreamCostMicros: 100000},
	}
	for _, model := range models {
		item := model
		s.models[item.ID] = &item
	}
}

func (s *Service) seedFeatureFlags(now time.Time) {
	flags := []admin.FeatureFlag{
		{Key: "story.deep_think", Name: "故事深度思考", Description: "故事生成时启用更长推理链。", Enabled: true, Scope: "members", Rollout: 100, UpdatedAt: now.AddDate(0, -1, 0), UpdatedBy: "林深"},
		{Key: "tools.image_beta", Name: "图像工具 BETA", Description: "开放多模型与历史结果面板。", Enabled: true, Scope: "members", Rollout: 60, UpdatedAt: now.AddDate(0, -1, 0), UpdatedBy: "林深"},
		{Key: "kids.mode", Name: "儿童创意乐园", Description: "启用严格审核与家长授权策略。", Enabled: true, Scope: "global", Rollout: 100, UpdatedAt: now.AddDate(0, -2, 0), UpdatedBy: "林深"},
		{Key: "export.video", Name: "视频导出", Description: "开放 MP4 动画合成队列。", Enabled: s.cfg.FFmpegPath != "", Scope: "global", Rollout: 100, UpdatedAt: now.AddDate(0, -3, 0), UpdatedBy: "林深"},
		{Key: "billing.wechat_pay", Name: "微信支付", Description: "生产支付渠道，需要商户证书。", Enabled: false, Scope: "global", Rollout: 0, UpdatedAt: now.AddDate(0, -4, 0), UpdatedBy: "林深"},
	}
	for _, flag := range flags {
		item := flag
		s.featureFlags[item.Key] = &item
	}
}

func (s *Service) seedAccounts(demoID, secondID, teacherID, studentID, kidID string) {
	for _, userID := range []string{demoID, secondID, teacherID, studentID, kidID} {
		if s.accounts[userID] == nil {
			s.accounts[userID] = &billing.Account{UserID: userID, UpdatedAt: time.Now().UTC()}
		}
	}
	now := time.Now().UTC()
	s.subscriptions[demoID] = &billing.Subscription{
		ID:        idgen.New("sub"),
		UserID:    demoID,
		PlanID:    "enjoy",
		PlanName:  "畅享版",
		Status:    "active",
		StartsAt:  now.AddDate(0, 0, -8),
		ExpiresAt: now.AddDate(0, 1, -8),
		AutoRenew: true,
	}
	s.users[demoID].Role = identity.RoleMember
}

func (s *Service) seedStory(story seededStory) {
	owner := s.users[story.OwnerID]
	if owner == nil {
		return
	}
	workID := idgen.New("wrk")
	cover := s.seedIllustration(story.Illustration+"-cover", owner.ID)
	work := &content.Work{
		ID:            workID,
		OwnerID:       owner.ID,
		OwnerName:     owner.Nickname,
		Type:          content.WorkTypeBook,
		Title:         story.Title,
		CoverURL:      cover,
		Style:         story.Style,
		Ratio:         "4:3",
		Language:      "zh-CN",
		AgeRange:      story.AgeRange,
		Tags:          append([]string(nil), story.Tags...),
		Status:        content.StatusPublished,
		SeriesID:      story.SeriesID,
		PageCount:     len(story.Narrations),
		LikeCount:     story.Likes,
		FavoriteCount: story.Favorites,
		ViewCount:     story.Views,
		CreatedAt:     story.PublishedAt.Add(-6 * 24 * time.Hour),
		UpdatedAt:     story.PublishedAt.Add(2 * time.Hour),
		PublishedAt:   timePtr(story.PublishedAt),
	}
	s.works[workID] = work
	book := &content.Book{
		WorkID:       workID,
		Step:         4,
		Theme:        story.Summary,
		Genre:        "童话",
		AgeRange:     story.AgeRange,
		Language:     "zh-CN",
		Perspective:  "第三人称",
		WordTarget:   900,
		Story:        strings.Join(story.Narrations, "\n\n"),
		Synopsis:     story.Summary,
		Moral:        "真正的勇敢，是愿意理解并照亮别人。",
		StoryVersion: 2,
		UpdatedAt:    work.UpdatedAt,
	}
	book.Shots = generateStoryboard(book.Story, story.Title, story.AgeRange)
	for i, character := range story.Characters {
		character.ID = idgen.New("chr")
		character.Style = story.Style
		character.Gender = "不限定"
		character.Prompt = character.Appearance + "，" + character.Style
		character.Status = "ready"
		character.CreatedAt = work.CreatedAt
		character.ImageURL = s.seedIllustration(fmt.Sprintf("%s-cast-%d", story.Illustration, i+1), owner.ID)
		book.Characters = append(book.Characters, character)
		s.characters[character.ID] = &content.LibraryCharacter{
			ID:         character.ID,
			OwnerID:    owner.ID,
			Name:       character.Name,
			Category:   character.Category,
			Appearance: character.Appearance,
			Style:      character.Style,
			ImageURL:   character.ImageURL,
			UseCount:   1,
			CreatedAt:  work.CreatedAt,
		}
	}
	s.books[workID] = book
	document := &editor.Document{
		SchemaVersion: editor.DocumentSchemaVersion,
		WorkID:        workID,
		Revision:      4,
		Meta: editor.Meta{
			Title:       story.Title,
			Author:      owner.Nickname,
			Institution: owner.OrganizationID,
			Style:       story.Style,
			Ratio:       "4:3",
			Language:    "zh-CN",
		},
		UpdatedAt: work.UpdatedAt,
	}
	pages := make([]editor.Page, 0, len(story.Narrations))
	for index, narration := range story.Narrations {
		kind := "page"
		if index == 0 {
			kind = "cover"
		}
		pageArt := s.seedIllustration(fmt.Sprintf("%s-%d", story.Illustration, index+1), owner.ID)
		page := editor.Page{
			ID:              idgen.New("pg"),
			Index:           index,
			Kind:            kind,
			Ratio:           "4:3",
			Background:      pageArt,
			BackgroundColor: "#FFF6E8",
			Narration:       narration,
			AudioVoiceID:    "star-gentle",
			Objects:         []editor.CanvasObject{},
		}
		if index == 0 {
			page.Objects = append(page.Objects, editor.CanvasObject{
				ID: idgen.New("obj"), Type: "text", X: 80, Y: 568, Width: 1040, Height: 136,
				Rotation: 0, ZIndex: 4, Visible: true, Locked: false, Name: "书名",
				Props: map[string]any{
					"text": story.Title, "fontSize": 82, "fontWeight": 700, "letterSpacing": 3,
					"color": "#172B4B", "align": "center", "fontFamily": "Microsoft YaHei",
				},
			})
		}
		if index < len(book.Shots) {
			book.Shots[index].PageID = page.ID
		}
		pages = append(pages, page)
	}
	document.Pages = pages
	s.documents[workID] = document
	s.addRevisionLocked(document, "发布版本", false)
	publication := &editor.Publication{
		ID:            idgen.New("pub"),
		WorkID:        workID,
		Kind:          "book",
		RevisionID:    s.revisions[workID][0].ID,
		Revision:      4,
		Title:         story.Title,
		Summary:       story.Summary,
		AuthorID:      owner.ID,
		AuthorName:    owner.Nickname,
		AuthorAvatar:  owner.AvatarURL,
		CoverURL:      cover,
		Ratio:         "4:3",
		Tags:          append([]string(nil), story.Tags...),
		SeriesID:      story.SeriesID,
		Style:         story.Style,
		AgeRange:      story.AgeRange,
		Pages:         copyValue(pages),
		LikeCount:     story.Likes,
		FavoriteCount: story.Favorites,
		ViewCount:     story.Views,
		Status:        content.StatusPublished,
		AIGCLabel:     AIGCPublicationLabel,
		CreatedAt:     story.PublishedAt,
		PublishedAt:   timePtr(story.PublishedAt),
	}
	s.publications[publication.ID] = publication
	reviewID := idgen.New("revw")
	s.reviews[reviewID] = &admin.ReviewItem{
		ID:            reviewID,
		PublicationID: publication.ID,
		WorkID:        workID,
		Title:         story.Title,
		CoverURL:      cover,
		AuthorName:    owner.Nickname,
		Status:        "approved",
		Risk:          "low",
		SubmittedAt:   story.PublishedAt.Add(-24 * time.Hour),
		ReviewedAt:    timePtr(story.PublishedAt.Add(-2 * time.Hour)),
		ReviewerName:  "顾审核",
	}
}

func (s *Service) seedDraft(ownerID, illustration, title, synopsis, style string, step int, updatedAt time.Time) {
	owner := s.users[ownerID]
	if owner == nil {
		return
	}
	workID := idgen.New("wrk")
	cover := s.seedIllustration(illustration+"-1", ownerID)
	work := &content.Work{
		ID:        workID,
		OwnerID:   ownerID,
		OwnerName: owner.Nickname,
		Type:      content.WorkTypeBook,
		Title:     title,
		CoverURL:  cover,
		Style:     style,
		Ratio:     "4:3",
		Language:  "zh-CN",
		AgeRange:  "3-6岁",
		Tags:      []string{"草稿", "原创"},
		Status:    content.StatusDraft,
		PageCount: 2,
		CreatedAt: updatedAt.Add(-48 * time.Hour),
		UpdatedAt: updatedAt,
	}
	s.works[workID] = work
	book := &content.Book{
		WorkID:       workID,
		Step:         step,
		Theme:        synopsis,
		Genre:        "童话",
		AgeRange:     work.AgeRange,
		Language:     "zh-CN",
		Perspective:  "第三人称",
		WordTarget:   600,
		Story:        "",
		Synopsis:     synopsis,
		StoryVersion: 1,
		Characters:   []content.Character{},
		Shots:        []content.Shot{},
		UpdatedAt:    updatedAt,
	}
	s.books[workID] = book
	document := s.newDocumentLocked(work, owner, book)
	document.UpdatedAt = updatedAt
	document.Pages[0].Background = cover
	document.Pages = append(document.Pages, editor.Page{
		ID:              idgen.New("pg"),
		Index:           1,
		Kind:            "page",
		Ratio:           "4:3",
		Background:      s.seedIllustration(illustration+"-2", ownerID),
		BackgroundColor: "#FFF8EE",
		Narration:       synopsis,
		Objects:         []editor.CanvasObject{},
	})
	s.documents[workID] = document
	s.addRevisionLocked(document, "最近保存", true)
}

func (s *Service) seedPendingReview(ownerID string, now time.Time) {
	owner := s.users[ownerID]
	if owner == nil {
		return
	}
	workID := idgen.New("wrk")
	cover := s.seedIllustration("promise-1", ownerID)
	work := &content.Work{
		ID:        workID,
		OwnerID:   ownerID,
		OwnerName: owner.Nickname,
		Type:      content.WorkTypeBook,
		Title:     "蓝色的约定",
		CoverURL:  cover,
		Style:     "清透水彩",
		Ratio:     "4:3",
		Language:  "zh-CN",
		AgeRange:  "6-10岁",
		Tags:      []string{"海洋", "亲情", "成长"},
		Status:    content.StatusPending,
		PageCount: 5,
		CreatedAt: now.AddDate(0, 0, -2),
		UpdatedAt: now.Add(-40 * time.Minute),
	}
	s.works[workID] = work
	book := &content.Book{
		WorkID: workID, Step: 4, Theme: "灯塔、约定与成长", Genre: "成长故事",
		AgeRange: work.AgeRange, Language: "zh-CN", Perspective: "第一人称",
		WordTarget: 800, Synopsis: "父亲出海前说，灯塔亮三次，就是回家的信号。",
		Story:        "父亲出海前说，灯塔亮三次，就是回家的信号。\n\n那天海上起了雾，我守着灯塔，一遍一遍数着光。\n\n风很大，我把自己的灯也点亮。\n\n天亮时，第一艘船从雾里回来。\n\n我终于明白，约定不是等待，而是彼此都朝对方走一步。",
		StoryVersion: 1, UpdatedAt: now.Add(-45 * time.Minute),
	}
	s.books[workID] = book
	document := &editor.Document{
		SchemaVersion: 1, WorkID: workID, Revision: 2,
		Meta:      editor.Meta{Title: work.Title, Author: owner.Nickname, Style: work.Style, Ratio: "4:3", Language: "zh-CN"},
		UpdatedAt: now.Add(-40 * time.Minute),
	}
	for i, narration := range splitStoryParagraphs(book.Story) {
		kind, background := "cover", cover
		if i > 0 {
			kind = "page"
			background = s.seedIllustration(fmt.Sprintf("promise-%d", i+1), ownerID)
		}
		document.Pages = append(document.Pages, editor.Page{
			ID: idgen.New("pg"), Index: i, Kind: kind, Ratio: work.Ratio,
			Background: background, BackgroundColor: "#ECF5F7", Narration: narration,
			Objects: []editor.CanvasObject{},
		})
	}
	s.documents[workID] = document
	s.addRevisionLocked(document, "提交审核", false)
	publication := &editor.Publication{
		ID: idgen.New("pub"), WorkID: workID, Kind: "book", RevisionID: s.revisions[workID][0].ID, Revision: 2,
		Title: work.Title, Summary: book.Synopsis, AuthorID: owner.ID, AuthorName: owner.Nickname,
		CoverURL: cover, Ratio: "4:3", Tags: append([]string(nil), work.Tags...), Style: work.Style, AgeRange: work.AgeRange,
		Pages: copyValue(document.Pages), Status: content.StatusPending, CreatedAt: now.Add(-40 * time.Minute),
	}
	s.publications[publication.ID] = publication
	review := &admin.ReviewItem{
		ID: idgen.New("revw"), PublicationID: publication.ID, WorkID: workID, Title: work.Title,
		CoverURL: cover, AuthorName: owner.Nickname, Status: "pending", Risk: "low", SubmittedAt: now.Add(-40 * time.Minute),
	}
	s.reviews[review.ID] = review
}

func (s *Service) seedBillingHistory(demoID, secondID string, now time.Time) {
	planOrder := &billing.Order{
		ID: idgen.New("ord"), UserID: demoID, UserName: s.users[demoID].Nickname, Kind: "plan", ProductID: "enjoy",
		ProductName: "畅享版 · 月度", AmountCents: 3900, Status: billing.OrderPaid, PaymentMethod: "wechat",
		ChannelTradeNo: "WX202611010001", CreatedAt: now.AddDate(0, 0, -8), PaidAt: timePtr(now.AddDate(0, 0, -8)),
	}
	s.orders[planOrder.ID] = planOrder
	pointsOrder := &billing.Order{
		ID: idgen.New("ord"), UserID: secondID, UserName: s.users[secondID].Nickname, Kind: "points", ProductID: "points_300",
		ProductName: "轻量积分包 · 300 积分", AmountCents: 1900, Points: 300, Status: billing.OrderPaid, PaymentMethod: "wechat",
		ChannelTradeNo: "WX202610280012", CreatedAt: now.AddDate(0, 0, -12), PaidAt: timePtr(now.AddDate(0, 0, -12)),
	}
	s.orders[pointsOrder.ID] = pointsOrder
	pendingOrder := &billing.Order{
		ID: idgen.New("ord"), UserID: secondID, UserName: s.users[secondID].Nickname, Kind: "plan", ProductID: "omni",
		ProductName: "全能版 · 月度", AmountCents: 7900, Status: billing.OrderPending, PaymentMethod: "wechat",
		CreatedAt: now.Add(-2 * time.Hour),
	}
	s.orders[pendingOrder.ID] = pendingOrder
	invoice := &billing.Invoice{
		ID: idgen.New("inv"), UserID: demoID, OrderID: planOrder.ID, Title: "星河文化工作室", TaxNumber: "91310000TEST0001",
		Email: "hello@example.com", AmountCents: 3900, Status: "processing", CreatedAt: now.AddDate(0, 0, -7),
	}
	s.invoices[invoice.ID] = invoice
	s.invites["STARFRIEND"] = &billing.Invite{
		ID: "inv_seed_starfri", Code: "STARFRIEND", InviterID: demoID, InviteeID: secondID, Status: "accepted", Reward: 50, Risk: "low",
		CreatedAt: now.AddDate(0, 0, -65), AcceptedAt: timePtr(now.AddDate(0, 0, -64)),
	}
}

func (s *Service) seedCMS(now time.Time) {
	articles := []cms.Article{
		{
			ID: idgen.New("art"), Type: cms.ArticleBlog, Title: "一本星页从灵感到成书，要经过哪些步骤？",
			Slug: "from-idea-to-picture-book", Summary: "我们拆解了星页创作流程里最重要的四个决定：故事、角色、分镜和场景。",
			CoverURL: s.seedIllustration("steps"),
			Tags:     []string{"创作方法", "星页", "教程"}, Status: "published",
			SEOKeywords: "AI故事,星页创作,星页",
			PublishedAt: now.AddDate(0, 0, -5), UpdatedAt: now.AddDate(0, 0, -5),
			Content: `<p>真正让一本星页成立的，不是单张漂亮的图，而是文字、画面和翻页节奏之间的互相成全。</p><h2>一、先找到情绪核心</h2><p>在写下情节之前，先写下你希望读者合上书时带走的那一种感觉。它可以是“被理解”，也可以是“世界仍然值得探索”。</p><h2>二、让角色拥有可被记住的特征</h2><p>不是每一个角色都需要复杂的背景，但主角应该有一件会反复出现的小物件或动作。它将成为画面的锚点。</p><h2>三、用分镜决定翻页</h2><p>星页的悬念往往发生在翻页之前。每一页结尾都可以留下一个小问题，让读者愿意继续翻下去。</p><h2>四、让画面保留呼吸</h2><p>文字不必解释所有事情。留白、光线和角色视线，往往比完整的说明更有力量。</p>`,
		},
		{
			ID: idgen.New("art"), Type: cms.ArticleBlog, Title: "如何写好一段适合儿童阅读的旁白",
			Slug: "narration-for-children", Summary: "短句、具体动作和可听见的声音，是让旁白自然流动的三个关键。",
			CoverURL: s.seedIllustration("narrator"),
			Tags:     []string{"写作", "旁白", "儿童"}, Status: "published",
			PublishedAt: now.AddDate(0, 0, -14), UpdatedAt: now.AddDate(0, 0, -14),
			Content: `<p>好的旁白不是把画面“讲一遍”，而是帮助读者听见画面里正在发生的声音。</p><p>试着把抽象的情绪换成具体动作：不说“她很难过”，而说“她把那封信折得很小，放进最里面的口袋”。</p><p>短句会让朗读更有呼吸，也能给插画留下空间。</p>`,
		},
		{
			ID: idgen.New("art"), Type: cms.ArticleChangelog, Title: "星页 1.0：四步创作、编辑器与作品广场",
			Slug: "starpage-1-0", Summary: "首个完整创作闭环上线：从故事生成到发布阅读，全部串通。",
			CoverURL: s.seedIllustration("news"),
			Tags:     []string{"更新日志", "产品"}, Status: "published",
			PublishedAt: now.AddDate(0, 0, -2), UpdatedAt: now.AddDate(0, 0, -2),
			Content: `<h2>新增</h2><ul><li>星页四步创作向导与 AI 故事生成</li><li>可撤销、可保存版本的画布编辑器</li><li>作品审核、发布与公开阅读快照</li><li>平台管理后台的独立登录与审核队列</li></ul><h2>优化</h2><p>统一了创作积分预扣与失败退回规则，生成任务支持 SSE 与轮询恢复。</p>`,
		},
		{
			ID: idgen.New("art"), Type: cms.ArticleTutorial, Title: "第一次使用星页：从空白页到一本完整的书",
			Slug: "first-picture-book", Summary: "面向新用户的 8 分钟上手教程，包含故事、角色、分镜和导出的注意事项。",
			CoverURL: s.seedIllustration("first-page"),
			Tags:     []string{"教程", "入门"}, Status: "published",
			PublishedAt: now.AddDate(0, -1, 0), UpdatedAt: now.AddDate(0, -1, 0),
			Content: `<p>打开创作台，选择“星页创作”。输入主题后，你可以先生成故事，也可以导入已经写好的文档。</p><p>故事确认后再抽取角色。角色的外观描述会作为后续场景生成的统一参考。</p><p>完成分镜与画布后，点击右上角的发布。作品会先进入审核队列，通过后才出现在广场。</p>`,
		},
	}
	for _, article := range articles {
		item := article
		s.articles[item.ID] = &item
	}
	banners := []cms.Banner{
		{ID: idgen.New("ban"), Title: "把想象，做成一本书", Subtitle: "AI 故事、角色、分镜、画布与配音，一站完成。", ImageURL: s.seedIllustration("invitation"), Link: "/studio", Placement: "home-hero", Sort: 1, Enabled: true},
		{ID: idgen.New("ban"), Title: "星河实验小学 · AIGC 创作周", Subtitle: "让每个孩子都能讲述自己的故事。", ImageURL: s.seedIllustration("workshop"), Link: "/edu", Placement: "home-secondary", Sort: 2, Enabled: true},
	}
	for _, banner := range banners {
		item := banner
		s.banners[item.ID] = &item
	}
	activities := []cms.Activity{
		{ID: idgen.New("act"), Title: "2026 年全国青少年原创星页征集", CoverURL: s.seedIllustration("award"), Level: "国家级", Kind: "竞赛", Summary: "用一页画，讲出你心里最想被听见的故事。", Content: "面向 6-15 岁青少年征集原创星页作品，分幼儿组、小学组和中学组。作品需提交完整故事、插画和作者说明。", Location: "线上征集", StartAt: now.AddDate(-1, 0, 0), EndAt: now.AddDate(2, 2, 0), SignupCount: 1286, Capacity: 5000, Status: "published", Featured: true, AllowSubmissions: true, JudgingCriteria: "创意与原创性 30%；叙事完整度 30%；视觉一致性 25%；儿童适龄与安全 15%。"},
		{ID: idgen.New("act"), Title: "城市里的自然观察员", CoverURL: s.seedIllustration("field-trip"), Level: "市级", Kind: "展演", Summary: "在放学路上发现一朵花、一只鸟和一个新的故事。", Content: "提交一份自然观察记录，可以是星页、摄影或短动画。优秀作品将在城市自然馆展出。", Location: "上海 · 城市自然馆", StartAt: now.AddDate(0, 1, 0), EndAt: now.AddDate(0, 4, 0), SignupCount: 846, Capacity: 2000, Status: "published", Featured: true},
		{ID: idgen.New("act"), Title: "和爸爸妈妈一起做一本书", CoverURL: s.seedIllustration("family"), Level: "校级", Kind: "活动", Summary: "一个周末，一张桌子，两个人，一本属于你们的书。", Content: "亲子共同完成一本 6-12 页的星页，鼓励使用家庭照片、手绘和声音。", Location: "星河实验小学", StartAt: now.AddDate(0, 0, 18), EndAt: now.AddDate(0, 0, 19), SignupCount: 62, Capacity: 80, Status: "published", Featured: true},
	}
	for _, activity := range activities {
		item := activity
		s.activities[item.ID] = &item
	}
	var competitionID string
	for id, activity := range s.activities {
		if activity.Kind == "竞赛" && activity.Status == "published" {
			competitionID = id
			break
		}
	}
	usedAuthors := map[string]bool{}
	judgeNames := []string{"顾审核", "唐运营"}
	for _, publication := range s.publications {
		if competitionID == "" || publication.Status != content.StatusPublished || usedAuthors[publication.AuthorID] {
			continue
		}
		usedAuthors[publication.AuthorID] = true
		scores := make([]cms.ActivityJudgeScore, 0, len(judgeNames))
		for index, judge := range judgeNames {
			scores = append(scores, cms.ActivityJudgeScore{
				JudgeID: fmt.Sprintf("adm_seed_judge_%d", index+1), JudgeName: judge,
				Score: 94 - index*3 - len(usedAuthors)*2, Comment: "叙事完整，角色与画面一致性较好。",
				CreatedAt: now.AddDate(0, 0, -3+index), UpdatedAt: now.AddDate(0, 0, -2+index),
			})
		}
		submission := &cms.ActivitySubmission{
			ID: idgen.New("subm"), ActivityID: competitionID, UserID: publication.AuthorID,
			UserName: publication.AuthorName, PublicationID: publication.ID, WorkID: publication.WorkID,
			Title: publication.Title, CoverURL: publication.CoverURL, Status: "approved",
			AverageScore: float64(scores[0].Score+scores[1].Score) / 2, JudgeCount: len(scores), Scores: scores,
			CreatedAt: now.AddDate(0, 0, -5), UpdatedAt: now.AddDate(0, 0, -2),
		}
		s.activitySubmissions[submission.ID] = submission
		if len(usedAuthors) == 2 {
			break
		}
	}
	faqs := []cms.FAQ{
		{ID: idgen.New("faq"), Category: "会员", Question: "畅享版和全能版有什么区别？", Answer: "畅享版适合完整的个人星页创作，包含 1200 积分和常用导出；全能版提供更大页数、角色一致性和 4K 动画，适合专业创作者。", Sort: 1},
		{ID: idgen.New("faq"), Category: "积分", Question: "生成失败的积分会退回吗？", Answer: "会。所有生成任务都会先预扣积分；如果任务失败或主动取消，预扣积分会自动退回，并在积分明细中留下记录。", Sort: 2},
		{ID: idgen.New("faq"), Category: "创作", Question: "我可以导入已经写好的故事吗？", Answer: "可以。支持 docx、txt、md、pdf 和图片导入。导入后仍可编辑故事、角色和分镜。", Sort: 3},
		{ID: idgen.New("faq"), Category: "版权", Question: "我创作的作品版权归谁？", Answer: "作品的原创表达权归创作者。使用 AI 生成内容时仍需遵守内容规范，并保留必要的 AIGC 标识。", Sort: 4},
		{ID: idgen.New("faq"), Category: "儿童", Question: "儿童模式有哪些保护？", Answer: "儿童模式使用更严格的内容审核、家长授权和更小的数据收集范围，部分公开与语音能力需要监护人确认。", Sort: 5},
	}
	for _, faq := range faqs {
		item := faq
		s.faqs[item.ID] = &item
	}
	s.notices[idgen.New("ntc")] = &cms.Notice{
		ID:        idgen.New("ntc"),
		Title:     "创作者公约更新",
		Body:      "我们更新了 AIGC 内容标识与未成年人保护规则，发布作品前请在发布页确认。",
		Level:     "info",
		Link:      "/blog/starpage-1-0",
		CreatedAt: now.AddDate(0, 0, -1),
	}
	s.feedbacks[idgen.New("fbk")] = &cms.Feedback{
		ID: idgen.New("fbk"), UserID: userIDByPhone(s, "13800138000"), UserName: "林小满",
		Content: "希望导出时可以选择只导出当前页面，做社交媒体分享会更方便。",
		Contact: "13800138000", Images: []string{}, Status: "pending",
		CreatedAt: now.Add(-3 * time.Hour), UpdatedAt: now.Add(-3 * time.Hour),
	}
}

func (s *Service) seedEducation(orgID, teacherID, classID string, now time.Time) {
	courses := []education.Course{
		{
			ID: idgen.New("crs"), Title: "用 AI 讲一个家乡故事", Summary: "从地方文化调研到星页成书，完成一次跨学科的创作项目。",
			CoverURL: s.seedIllustration("hometown"), Grade: "小学 3-6 年级",
			Category: "AIGC 创作", Level: "精品课", LessonCount: 4, Duration: 180, TeacherName: "苏老师", TeacherTitle: "信息科技教师",
			StudentCount: 1286, Rating: 4.9, Status: "published", Featured: true, CreatedAt: now.AddDate(0, -4, 0),
			Lessons: []education.Lesson{
				{ID: idgen.New("lsn"), Title: "发现家乡的独特细节", Summary: "用五感观察卡记录街区、食物和人物。", Duration: 35, Sort: 1, Content: "从学校出发，选择一条熟悉的街道，用五个问题开始观察。"},
				{ID: idgen.New("lsn"), Title: "把观察变成故事", Summary: "用“人物—愿望—阻碍—改变”搭建故事骨架。", Duration: 40, Sort: 2, Content: "每个人物都应该有一个具体、可以行动的愿望。"},
				{ID: idgen.New("lsn"), Title: "AI 画面与角色一致性", Summary: "建立角色卡和视觉锚点，生成统一风格的画面。", Duration: 45, Sort: 3, Content: "在提示词中固定角色外观与核心物件，减少跨页漂移。"},
				{ID: idgen.New("lsn"), Title: "分享与数字出版", Summary: "完成审核、配乐和导出，发布班级作品集。", Duration: 60, Sort: 4, Content: "发布前检查文字、图像、音频和未成年人隐私信息。"},
			},
		},
		{
			ID: idgen.New("crs"), Title: "文字、画面与声音的叙事表达", Summary: "面向语文与美术教师的跨学科教学案例课。",
			CoverURL: s.seedIllustration("listening"), Grade: "教师培训",
			Category: "教师赋能", Level: "专题课", LessonCount: 3, Duration: 120, TeacherName: "周予安", TeacherTitle: "课程设计师",
			StudentCount: 742, Rating: 4.8, Status: "published", Featured: true, CreatedAt: now.AddDate(0, -3, 0),
			Lessons: []education.Lesson{
				{ID: idgen.New("lsn"), Title: "星页中的留白", Duration: 40, Sort: 1, Summary: "文字与图像如何互相补充。", Content: "不是所有信息都要被画出来，留白让读者参与。"},
				{ID: idgen.New("lsn"), Title: "声音如何改变节奏", Duration: 40, Sort: 2, Summary: "旁白、音效和翻页之间的关系。", Content: "在翻页前留半拍，悬念会自然出现。"},
				{ID: idgen.New("lsn"), Title: "课堂项目评估", Duration: 40, Sort: 3, Summary: "从创意、叙事、视觉和协作四个维度反馈。", Content: "避免只用画得像不像评价学生作品。"},
			},
		},
		{
			ID: idgen.New("crs"), SchoolID: orgID, Title: "三年级 · 家乡故事创作课", Summary: "星河实验小学三年级校本课程，从观察练习到班级作品集。",
			CoverURL: s.seedIllustration("schoolyard"), Grade: "三年级",
			Category: "校本课程", Level: "必修", LessonCount: 5, Duration: 240, TeacherName: "苏老师", TeacherTitle: "信息科技教师",
			StudentCount: 28, Rating: 4.9, Status: "published", Featured: false, CreatedAt: now.AddDate(0, -2, 0),
			Lessons: []education.Lesson{
				{ID: idgen.New("lsn"), Title: "开场：我最熟悉的角落", Duration: 40, Sort: 1, Summary: "用照片和手绘记录一个熟悉地点。", Content: "选择一个每天都会经过、却很少认真看的地方。"},
				{ID: idgen.New("lsn"), Title: "故事工坊", Duration: 50, Sort: 2, Summary: "小组互讲，投票选择最想完成的故事。", Content: "故事需要有具体的愿望和一个可以看见的变化。"},
				{ID: idgen.New("lsn"), Title: "角色与分镜", Duration: 50, Sort: 3, Summary: "完成角色卡与 6 页分镜。", Content: "为角色设计一个会重复出现的小物件。"},
				{ID: idgen.New("lsn"), Title: "画布与旁白", Duration: 50, Sort: 4, Summary: "完成画面排版和朗读。", Content: "检查每页文字量，不要挡住角色视线。"},
				{ID: idgen.New("lsn"), Title: "班级展映", Duration: 50, Sort: 5, Summary: "互评、修改并发布班级作品集。", Content: "评价创意、叙事、视觉和协作，而不只是绘画技巧。"},
			},
		},
	}
	for _, course := range courses {
		item := course
		s.courses[item.ID] = &item
		if item.SchoolID == orgID {
			classOne := s.classes[classID]
			if classOne != nil {
				classOne.CourseIDs = append(classOne.CourseIDs, item.ID)
			}
		}
	}
	templates := []education.OrgTemplate{
		{
			ID: idgen.New("tpl"), OrganizationID: orgID, Title: "五感观察学习单",
			Type: "worksheet", Grade: "三至六年级", Subject: "语文 / 综合实践",
			Summary: "引导学生从声音、气味、触感、颜色和人物动作记录一个熟悉地点。",
			Content: "观察地点：\n我听见：\n我闻到：\n我摸到：\n我看到的三种颜色：\n这里发生的一个人物动作：\n如果这个地方会说话，它想说：",
			Tags:    []string{"观察", "写作", "学习单"}, Status: "published", UsageCount: 18,
			CreatedBy: "苏老师", CreatedAt: now.AddDate(0, -2, -8), UpdatedAt: now.AddDate(0, -1, -2),
		},
		{
			ID: idgen.New("tpl"), OrganizationID: orgID, Title: "星页创作四维评价量表",
			Type: "rubric", Grade: "小学全段", Subject: "语文 / 美术",
			Summary: "从创意、叙事、视觉和协作四个维度提供可观察的课堂反馈。",
			Content: "创意：是否有独特视角？\n叙事：人物愿望与变化是否清楚？\n视觉：角色与场景是否一致？\n协作：是否倾听并回应同伴建议？\n每条按 1-4 分记录证据，不只评价绘画技巧。",
			Tags:    []string{"评价", "星页", "课堂"}, Status: "published", UsageCount: 27,
			CreatedBy: "周予安", CreatedAt: now.AddDate(0, -3, 0), UpdatedAt: now.AddDate(0, 0, -6),
		},
	}
	for _, template := range templates {
		item := template
		s.orgTemplates[item.ID] = &item
	}
	assignment := &education.Assignment{
		ID: idgen.New("asg"), OrganizationID: orgID, ClassID: classID, CourseID: courses[2].ID,
		Title: "我的家乡故事 · 6 页星页", Description: "完成一个 6 页以内的原创星页，包含角色卡、故事和至少三页场景画面。",
		DueAt: now.AddDate(0, 0, 12), Status: "active", SubmittedCount: 0, TotalCount: 28,
		CreatedAt: now.AddDate(0, 0, -6),
	}
	s.assignments[assignment.ID] = assignment
	s.consultations[idgen.New("edu")] = &education.Consultation{
		ID: idgen.New("edu"), School: "杭州市云栖小学", Contact: "王老师", Phone: "13800009999",
		Needs: "希望建设校级 AIGC 创作课程，约 1200 名学生。", Status: "contacted", CreatedAt: now.AddDate(0, 0, -3),
	}
}

func (s *Service) seedCommunity(secondID string, now time.Time) {
	demoID := userIDByPhone(s, "13800138000")
	var publicationID, title, workID string
	for _, publication := range s.publications {
		if publication.Status == content.StatusPublished && publication.Title == "月亮邮递员" {
			publicationID, title, workID = publication.ID, publication.Title, publication.WorkID
			break
		}
	}
	if publicationID == "" {
		return
	}
	report := &community.Report{
		ID: idgen.New("rpt"), ReporterID: secondID, ReporterName: s.users[secondID].Nickname,
		PublicationID: publicationID, PublicationTitle: title, WorkID: workID,
		Reason: "疑似不当内容", Detail: "请在人工复核时检查第 4 页的文字描述。",
		Status: community.ReportPending, CreatedAt: now.Add(-5 * time.Hour), UpdatedAt: now.Add(-5 * time.Hour),
	}
	s.reports[report.ID] = report
	s.comments[publicationID] = append(s.comments[publicationID], &community.Comment{
		ID: idgen.New("cmt"), PublicationID: publicationID, UserID: secondID, UserName: s.users[secondID].Nickname,
		Content: "月光那页的留白太好了，孩子读完安静了很久。", Status: "visible", CreatedAt: now.Add(-2 * time.Hour),
	}, &community.Comment{
		ID: idgen.New("cmt"), PublicationID: publicationID, UserID: demoID, UserName: "林小满",
		Content: "谢谢你看到那一页，那是我最喜欢的分镜。", Status: "visible", CreatedAt: now.Add(-90 * time.Minute),
	})
	if s.likes[publicationID] == nil {
		s.likes[publicationID] = map[string]time.Time{}
	}
	s.likes[publicationID][secondID] = now.AddDate(0, 0, -1)
}

func (s *Service) seedJobs(demoID, secondID string, now time.Time) {
	owner := s.users[demoID]
	var workID string
	for _, work := range s.works {
		if work.OwnerID == demoID && work.Status == content.StatusPublished {
			workID = work.ID
			break
		}
	}
	jobs := []ai.Job{
		{
			ID: idgen.New("job"), OwnerID: demoID, WorkID: workID, Capability: ai.CapStory, Provider: "starpage-text",
			Model: "starpage-story-v1", Status: ai.JobSucceeded, Progress: 100, Stage: "已完成",
			Input: map[string]any{"prompt": "一个关于月亮邮递员的故事"}, Output: map[string]any{"story": "故事已生成"},
			Cost: 1, OriginalCost: 2, Attempts: 1, CostMicros: 800000, QueueName: "queue:text",
			CreatedAt: now.AddDate(0, 0, -3), StartedAt: timePtr(now.AddDate(0, 0, -3)), CompletedAt: timePtr(now.AddDate(0, 0, -3).Add(8 * time.Second)),
		},
		{
			ID: idgen.New("job"), OwnerID: demoID, WorkID: workID, Capability: ai.CapPageImage, Provider: "starpage-image",
			Model: "starpage-illustration-v2", Status: ai.JobSucceeded, Progress: 100, Stage: "已完成",
			Input: map[string]any{"prompt": "云朵邮局的夜景，月光与纸鹤"}, Output: map[string]any{"images": []string{s.works[workID].CoverURL}},
			Cost: 3, OriginalCost: 5, Attempts: 1, CostMicros: 1500000, QueueName: "queue:image",
			CreatedAt: now.AddDate(0, 0, -3).Add(12 * time.Minute), StartedAt: timePtr(now.AddDate(0, 0, -3).Add(12 * time.Minute)), CompletedAt: timePtr(now.AddDate(0, 0, -3).Add(12*time.Minute + 20*time.Second)),
		},
		{
			ID: idgen.New("job"), OwnerID: secondID, WorkID: "", Capability: ai.CapImage, Provider: "starpage-image",
			Model: "starpage-illustration-v2", Status: ai.JobFailed, Progress: 100, Stage: "生成失败",
			Input: map[string]any{"prompt": "雾中的灯塔，蓝绿色调"}, Error: "上游超时，已自动释放积分",
			Cost: 2, OriginalCost: 2, Attempts: 2, CostMicros: 1500000, QueueName: "queue:image",
			CreatedAt: now.Add(-4 * time.Hour), StartedAt: timePtr(now.Add(-4 * time.Hour)), CompletedAt: timePtr(now.Add(-4*time.Hour + time.Minute)),
		},
	}
	for _, job := range jobs {
		item := job
		s.jobsByID[item.ID] = &item
	}
	_ = owner
}

func (s *Service) seedNotifications(userID string, now time.Time) {
	notifications := []*identity.Notification{
		{ID: idgen.New("ntf"), UserID: userID, Kind: "system", Title: "欢迎回来，小满", Body: "本周的创作灵感已经更新，去看看新的主题吧。", Link: "/tools", CreatedAt: now.Add(-25 * time.Minute)},
		{ID: idgen.New("ntf"), UserID: userID, Kind: "review", Title: "作品审核通过", Body: "《月亮邮递员》已经在广场发布，并获得了第一枚收藏。", Link: "/read", CreatedAt: now.AddDate(0, 0, -3)},
		{ID: idgen.New("ntf"), UserID: userID, Kind: "billing", Title: "会员续期提醒", Body: "畅享版将在 22 天后到期，你可以随时管理自动续费。", Link: "/membership", Read: true, CreatedAt: now.AddDate(0, 0, -1)},
	}
	for _, notification := range notifications {
		s.notifications[notification.ID] = notification
	}
}

func (s *Service) seedAudits(now time.Time) {
	adminUser := adminByUsername(s, "admin")
	reviewer := adminByUsername(s, "reviewer")
	if adminUser == nil || reviewer == nil {
		return
	}
	s.audits = append(s.audits,
		&admin.AuditLog{
			ID: idgen.New("aud"), ActorID: reviewer.ID, ActorName: reviewer.DisplayName, ActorType: "admin",
			Action: "admin.review.approve", ResourceType: "publication", ResourceID: "seed", Summary: "审核通过《月亮邮递员》",
			IP: "10.10.8.22", CreatedAt: now.AddDate(0, 0, -3),
		},
		&admin.AuditLog{
			ID: idgen.New("aud"), ActorID: adminUser.ID, ActorName: adminUser.DisplayName, ActorType: "admin",
			Action: "admin.pricing.update", ResourceType: "pricing", ResourceID: ai.CapPageImage, Summary: "调整 AI 场景生图价格",
			IP: "10.10.8.10", CreatedAt: now.AddDate(0, 0, -2),
		},
		&admin.AuditLog{
			ID: idgen.New("aud"), ActorID: adminUser.ID, ActorName: adminUser.DisplayName, ActorType: "admin",
			Action: "admin.login", ResourceType: "admin", ResourceID: adminUser.ID, Summary: "管理员登录",
			IP: "10.10.8.10", CreatedAt: now.Add(-2 * time.Hour),
		},
	)
}

func mustPasswordHash(password string) string {
	hash, err := identity.HashPassword(password)
	if err != nil {
		panic(err)
	}
	return hash
}

func timePtr(value time.Time) *time.Time {
	copy := value
	return &copy
}

func userSuffix(seed int) string {
	base := fmt.Sprintf("U%04d", seed+1)
	return base
}

func userIDByPhone(s *Service, phone string) string {
	for _, user := range s.users {
		if user.Phone == phone {
			return user.ID
		}
	}
	return ""
}

func adminByUsername(s *Service, username string) *identity.Admin {
	for _, adminUser := range s.admins {
		if adminUser.Username == username {
			return adminUser
		}
	}
	return nil
}
