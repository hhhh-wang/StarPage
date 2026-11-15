package app

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/hhhh-wang/starpage/internal/cms"
	"github.com/hhhh-wang/starpage/internal/identity"
)

func TestPostgresCMSPublishedReadVersionAndAtomicRollback(t *testing.T) {
	s, cfg, connection := postgresServiceFixture(t)
	ctx := context.Background()
	actor := identityRepositorySuperActor(t, s)
	var article *cms.Article
	input := cms.ArticleInput{Article: cms.Article{Title: "关系仓储文章", Slug: "repository-article", Type: "blog", Status: "published", Summary: "原文章摘要", Content: "<h2>保留正文</h2><script>fixture()</script>"}}
	if err := s.runStateStep(ctx, func() error { var err error; article, err = s.SaveArticle(actor, input); return err }); err != nil {
		t.Fatal(err)
	}
	replica, err := Open(ctx, cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(replica.Close)
	read, err := replica.ArticleContext(ctx, article.Slug)
	if err != nil || !strings.Contains(read.Content, "<h2>保留正文</h2>") || strings.Contains(read.Content, "<script>") || !read.UpdatedAt.Equal(article.UpdatedAt) {
		t.Fatal("公开文章未从关系表安全读取完整正文和版本", err)
	}
	if _, err := connection.Exec(ctx, `CREATE FUNCTION fail_article_write() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'isolated article transaction failure'; END $$;
		CREATE TRIGGER fail_article_write BEFORE UPDATE ON articles FOR EACH ROW EXECUTE FUNCTION fail_article_write()`); err != nil {
		t.Fatal(err)
	}
	input.Article.ID, input.Article.Title, input.ExpectedUpdatedAt = article.ID, "未提交的文章标题", &read.UpdatedAt
	if err := s.runStateStep(ctx, func() error { _, err := s.SaveArticle(actor, input); return err }); err == nil {
		t.Fatal("文章子事务故障仍返回成功")
	}
	read, err = replica.ArticleContext(ctx, article.Slug)
	if err != nil || read.Title != article.Title {
		t.Fatal("回滚仍改变公开文章", err)
	}
	if _, err := connection.Exec(ctx, `DROP TRIGGER fail_article_write ON articles`); err != nil {
		t.Fatal(err)
	}
	if err := s.runStateStep(ctx, func() error { _, err := s.SaveArticle(actor, input); return err }); err != nil {
		t.Fatal("查询原版本后无法恢复文章保存", err)
	}
	read, err = replica.ArticleContext(ctx, article.Slug)
	if err != nil || read.Title != input.Title {
		t.Fatal("文章合法修改没有跨实例生效", err)
	}
	if _, err := replica.AdminCMSCatalogContext(ctx, identity.Actor{UserID: "missing-user", Role: "super_admin"}); err == nil {
		t.Fatal("伪造角色读取了后台 CMS")
	}
	input.Article.Status, input.ExpectedUpdatedAt = "draft", &read.UpdatedAt
	if err := s.runStateStep(ctx, func() error { _, err := s.SaveArticle(actor, input); return err }); err != nil {
		t.Fatal(err)
	}
	if _, err := replica.ArticleContext(ctx, article.Slug); err == nil {
		t.Fatal("草稿仍可匿名读取")
	}
}
