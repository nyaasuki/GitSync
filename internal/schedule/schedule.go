// Package schedule 解析同步频率代码并计算下次运行时间。
//
// 支持的代码：1h、6h、12h（固定间隔）、daily@HH:MM（每天本地时间）、manual（仅手动）。
package schedule

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

func Validate(code string) error {
	_, err := Next(code, time.Now())
	return err
}

// Next 返回 from 之后的下一次运行时间；manual 返回 nil
func Next(code string, from time.Time) (*time.Time, error) {
	switch code {
	case "manual":
		return nil, nil
	case "1h", "6h", "12h":
		h, _ := strconv.Atoi(strings.TrimSuffix(code, "h"))
		t := from.Add(time.Duration(h) * time.Hour)
		return &t, nil
	}
	if hm, ok := strings.CutPrefix(code, "daily@"); ok {
		hh, mm, ok := strings.Cut(hm, ":")
		h, err1 := strconv.Atoi(hh)
		m, err2 := strconv.Atoi(mm)
		if !ok || err1 != nil || err2 != nil || len(hh) != 2 || len(mm) != 2 || h > 23 || m > 59 {
			return nil, fmt.Errorf("无效的同步频率 %q", code)
		}
		t := time.Date(from.Year(), from.Month(), from.Day(), h, m, 0, 0, from.Location())
		if !t.After(from) {
			t = t.AddDate(0, 0, 1)
		}
		return &t, nil
	}
	return nil, fmt.Errorf("无效的同步频率 %q", code)
}

// NextMs 是 Next 的毫秒版本，供存储层直接使用
func NextMs(code string, from time.Time) *int64 {
	t, err := Next(code, from)
	if err != nil || t == nil {
		return nil
	}
	ms := t.UnixMilli()
	return &ms
}
