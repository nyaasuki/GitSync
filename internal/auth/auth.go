// Package auth 提供密码哈希、会话令牌和登录失败限流。
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

func HashPassword(pw string) (string, error) {
	h, err := bcrypt.GenerateFromPassword([]byte(pw), 12)
	return string(h), err
}

func CheckPassword(hash, pw string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(pw)) == nil
}

// 用户不存在时也做一次等价耗时的比对，避免通过响应时间探测用户名
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("gitsync-dummy"), 12)

func CheckPasswordTimingSafe(hash string, found bool, pw string) bool {
	if !found {
		bcrypt.CompareHashAndPassword(dummyHash, []byte(pw))
		return false
	}
	return CheckPassword(hash, pw)
}

// NewToken 返回发给浏览器的会话令牌，以及存进数据库的哈希
func NewToken() (token, hash string) {
	b := make([]byte, 32)
	rand.Read(b)
	token = base64.RawURLEncoding.EncodeToString(b)
	return token, HashToken(token)
}

func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// GeneratePassword 生成首次启动用的随机管理员密码（去掉易混淆字符）
func GeneratePassword() string {
	const alphabet = "abcdefghjkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	b := make([]byte, 16)
	rand.Read(b)
	for i := range b {
		b[i] = alphabet[int(b[i])%len(alphabet)]
	}
	return string(b)
}

// Limiter：同一 key（IP + 用户名）连续失败 MaxFails 次后锁定 LockFor
type Limiter struct {
	MaxFails int
	LockFor  time.Duration
	now      func() time.Time

	mu    sync.Mutex
	state map[string]*entry
}

type entry struct {
	fails       int
	lockedUntil time.Time
	touched     time.Time
}

func NewLimiter(maxFails int, lockFor time.Duration) *Limiter {
	return &Limiter{MaxFails: maxFails, LockFor: lockFor, now: time.Now, state: map[string]*entry{}}
}

// Check 返回是否允许尝试；被锁定时给出剩余时间
func (l *Limiter) Check(key string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if e, ok := l.state[key]; ok {
		if wait := e.lockedUntil.Sub(l.now()); wait > 0 {
			return false, wait
		}
	}
	return true, 0
}

// Fail 记录一次失败，返回剩余可尝试次数（0 表示刚被锁定）
func (l *Limiter) Fail(key string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	e := l.state[key]
	if e == nil {
		e = &entry{}
		l.state[key] = e
	}
	e.fails++
	e.touched = now
	if e.fails >= l.MaxFails {
		e.fails = 0
		e.lockedUntil = now.Add(l.LockFor)
		return 0
	}
	l.gc(now)
	return l.MaxFails - e.fails
}

func (l *Limiter) Success(key string) {
	l.mu.Lock()
	delete(l.state, key)
	l.mu.Unlock()
}

// gc 清理一小时没动静的记录，防止被大量随机用户名撑大内存
func (l *Limiter) gc(now time.Time) {
	if len(l.state) < 1024 {
		return
	}
	for k, e := range l.state {
		if now.Sub(e.touched) > time.Hour && now.After(e.lockedUntil) {
			delete(l.state, k)
		}
	}
}
