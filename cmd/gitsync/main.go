// gitsync：把 GitHub 仓库定时镜像到自建 GitLab 的单租户服务。
//
//	gitsync serve                    启动服务
//	gitsync admin reset-password     重置管理员密码（会注销所有会话）
//	gitsync version
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	gitsync "github.com/nyaasuki/GitSync"
	"github.com/nyaasuki/GitSync/internal/api"
	"github.com/nyaasuki/GitSync/internal/auth"
	"github.com/nyaasuki/GitSync/internal/db"
	"github.com/nyaasuki/GitSync/internal/engine"
	"github.com/nyaasuki/GitSync/internal/events"
	"github.com/nyaasuki/GitSync/internal/secret"
	"github.com/nyaasuki/GitSync/internal/store"
)

var version = "v0.1.0-dev" // 发布时用 -ldflags "-X main.version=..." 覆盖

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "serve":
		err = serve(os.Args[2:])
	case "admin":
		if len(os.Args) < 3 || os.Args[2] != "reset-password" {
			usage()
			os.Exit(2)
		}
		err = resetPassword(os.Args[3:])
	case "version":
		fmt.Println(version)
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "错误:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `用法:
  gitsync serve [-addr :8686] [-data ./data] [-web ./dist]
  gitsync admin reset-password [-data ./data] [-username admin] [-password 新密码]
  gitsync version

环境变量: GITSYNC_ADDR, GITSYNC_DATA_DIR, GITSYNC_WEB_DIR, GITSYNC_TRUST_PROXY=1,
          GITSYNC_GITHUB_URL（默认 https://github.com）, GITSYNC_GITHUB_API（默认 https://api.github.com）,
          GITSYNC_ADMIN_PASSWORD / GITSYNC_ADMIN_PASSWORD_FILE（仅首次启动时作为管理员初始密码）
`)
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

type app struct {
	store *store.Store
	close func()
}

func open(dataDir string) (*app, error) {
	if err := os.MkdirAll(filepath.Join(dataDir, "repos"), 0o755); err != nil {
		return nil, err
	}
	box, err := secret.LoadOrCreate(filepath.Join(dataDir, "secret.key"))
	if err != nil {
		return nil, err
	}
	d, err := db.Open(filepath.Join(dataDir, "gitsync.db"))
	if err != nil {
		return nil, err
	}
	return &app{store: store.New(d, box), close: func() { d.Close() }}, nil
}

func serve(args []string) error {
	fset := flag.NewFlagSet("serve", flag.ExitOnError)
	addr := fset.String("addr", env("GITSYNC_ADDR", ":8686"), "监听地址")
	dataDir := fset.String("data", env("GITSYNC_DATA_DIR", "./data"), "数据目录（数据库、密钥、仓库缓存）")
	webDir := fset.String("web", env("GITSYNC_WEB_DIR", ""), "前端静态文件目录（不填则使用内嵌前端，若有）")
	fset.Parse(args)

	log := slog.New(slog.NewTextHandler(os.Stdout, nil))
	if _, err := exec.LookPath("git"); err != nil {
		return errors.New("找不到 git，请先安装 git")
	}
	if _, err := exec.Command("git", "lfs", "version").Output(); err != nil {
		log.Warn("未检测到 git-lfs，开启了 LFS 的镜像将同步失败")
	}

	a, err := open(*dataDir)
	if err != nil {
		return err
	}
	defer a.close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := bootstrapAdmin(ctx, a.store, log); err != nil {
		return err
	}

	hub := events.NewHub()
	mgr := engine.New(engine.Config{
		DataDir:   *dataDir,
		GitHubURL: env("GITSYNC_GITHUB_URL", "https://github.com"),
		GitHubAPI: env("GITSYNC_GITHUB_API", "https://api.github.com"),
	}, a.store, hub, log)

	web, webSource := pickWeb(*webDir)
	srv := &api.Server{
		Store: a.store, Engine: mgr, Hub: hub, Log: log, Version: version, Web: web,
		TrustProxy: os.Getenv("GITSYNC_TRUST_PROXY") == "1",
	}
	httpSrv := &http.Server{Addr: *addr, Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second}

	go mgr.Run(ctx)
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		httpSrv.Shutdown(shutdown)
	}()

	log.Info("GitSync 已启动", "addr", *addr, "data", *dataDir, "version", version, "web", webSource)
	if web == nil {
		log.Info("当前没有前端页面：开发时请运行 pnpm dev 并打开 http://localhost:5173；或先 pnpm build 再重启本服务")
	}
	if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// pickWeb 决定前端页面从哪里来：-web 指定的目录 > 内嵌（-tags embedui）> 当前目录下已构建的 dist/
func pickWeb(dir string) (fs.FS, string) {
	if dir != "" {
		return os.DirFS(dir), dir
	}
	if web := gitsync.WebFS(); web != nil {
		return web, "内嵌"
	}
	if st, err := os.Stat(filepath.Join("dist", "index.html")); err == nil && !st.IsDir() {
		return os.DirFS("dist"), "./dist（上次 pnpm build 的产物，改代码后需重新构建）"
	}
	return nil, "无"
}

// initialPassword 读取预设的初始管理员密码：GITSYNC_ADMIN_PASSWORD_FILE（适合 Docker secrets）优先于 GITSYNC_ADMIN_PASSWORD。
// 都没设置时返回空字符串，表示随机生成。
func initialPassword() (string, error) {
	if path := os.Getenv("GITSYNC_ADMIN_PASSWORD_FILE"); path != "" {
		b, err := os.ReadFile(path)
		if err != nil {
			return "", fmt.Errorf("读取 GITSYNC_ADMIN_PASSWORD_FILE：%w", err)
		}
		// 文件末尾的换行是编辑器加的，不算密码
		return validPassword(strings.TrimRight(string(b), "\r\n"), "GITSYNC_ADMIN_PASSWORD_FILE")
	}
	if pw := os.Getenv("GITSYNC_ADMIN_PASSWORD"); pw != "" {
		return validPassword(pw, "GITSYNC_ADMIN_PASSWORD")
	}
	return "", nil
}

func validPassword(pw, source string) (string, error) {
	if len([]rune(pw)) < 8 {
		return "", fmt.Errorf("%s 中的密码至少 8 位", source)
	}
	if strings.TrimSpace(pw) != pw {
		return "", fmt.Errorf("%s 中的密码首尾不能有空格", source)
	}
	return pw, nil
}

// bootstrapAdmin：单租户实例首次启动时创建唯一的管理员账号。
// 预设了初始密码就用它（不打印）；否则随机生成，只在日志里打印这一次。
// 已有管理员时预设密码不生效，改密码请用 admin reset-password。
func bootstrapAdmin(ctx context.Context, st *store.Store, log *slog.Logger) error {
	preset, err := initialPassword()
	if err != nil {
		return err
	}
	n, err := st.CountUsers(ctx)
	if err != nil {
		return err
	}
	if n > 0 {
		if preset != "" {
			log.Warn("已存在管理员账号，忽略预设的初始密码；如需修改请运行 gitsync admin reset-password")
		}
		return nil
	}
	pw := preset
	if pw == "" {
		pw = auth.GeneratePassword()
	}
	hash, err := auth.HashPassword(pw)
	if err != nil {
		return err
	}
	if err := st.CreateUser(ctx, "admin", "管理员", hash); err != nil {
		return err
	}
	if preset != "" {
		log.Info("已使用预设的初始密码创建管理员账号", "username", "admin")
		return nil
	}
	// 密码单独占一行、行尾不留任何字符：之前用方框对齐，复制时容易带上补位空格导致登录失败
	fmt.Print("\n已创建管理员账号（密码只显示这一次，请妥善保存）\n")
	fmt.Print("  用户名：admin\n")
	fmt.Print("  密码：\n")
	fmt.Printf("%s\n", pw)
	fmt.Print("忘记密码时运行：gitsync admin reset-password\n\n")
	log.Info("created initial admin user")
	return nil
}

func resetPassword(args []string) error {
	fset := flag.NewFlagSet("reset-password", flag.ExitOnError)
	dataDir := fset.String("data", env("GITSYNC_DATA_DIR", "./data"), "数据目录")
	username := fset.String("username", "admin", "用户名")
	password := fset.String("password", "", "新密码（不填则随机生成）")
	fset.Parse(args)

	pw := *password
	if pw == "" {
		pw = auth.GeneratePassword()
	} else if len(pw) < 8 {
		return errors.New("密码至少 8 位")
	}
	a, err := open(*dataDir)
	if err != nil {
		return err
	}
	defer a.close()
	hash, err := auth.HashPassword(pw)
	if err != nil {
		return err
	}
	if err := a.store.SetPassword(context.Background(), *username, hash); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return fmt.Errorf("用户 %q 不存在", *username)
		}
		return err
	}
	fmt.Printf("已重置 %s 的密码，所有已登录的会话已失效。\n", *username)
	if *password == "" {
		fmt.Printf("新密码: %s\n", pw)
	}
	return nil
}
