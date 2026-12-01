// Package browser owns fixed Auth site policy and scoped target lifetimes.
package browser

type Policy struct {
	LoginURL   string
	CookieURL  string
	CookieName string
}

func Site(site string) (Policy, bool) {
	switch site {
	case "xiaohongshu":
		return Policy{"https://www.xiaohongshu.com/login", "https://www.xiaohongshu.com", "a1"}, true
	case "jimeng":
		return Policy{"https://jimeng.jianying.com/ai-tool/user/login", "https://jimeng.jianying.com", "sessionid"}, true
	}
	return Policy{}, false
}
