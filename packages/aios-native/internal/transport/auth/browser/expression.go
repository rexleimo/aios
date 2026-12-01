package browser

import "github.com/rexleimo/aios/packages/aios-native/internal/transport/auth/presentation"

func expression(username, password string) string {
	return `(() => {
 const inputs = document.querySelectorAll('input');
 for (const inp of inputs) {
  const t = (inp.type || '').toLowerCase();
  const ph = (inp.placeholder || '').toLowerCase();
  const name = (inp.name || '').toLowerCase();
  const id = (inp.id || '').toLowerCase();
  if (t === 'password') {
   const nativeSetter = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set;
   nativeSetter.call(inp, ` + presentation.Quote(password) + `);
   inp.dispatchEvent(new Event('input', { bubbles: true }));
   inp.dispatchEvent(new Event('change', { bubbles: true }));
  }
  if ((t === 'text' || t === 'tel') &&
      (ph.includes('手机') || ph.includes('号') || ph.includes('phone') ||
       name.includes('user') || id.includes('user') || name.includes('phone') || id.includes('phone'))) {
   const nativeSetter = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set;
   nativeSetter.call(inp, ` + presentation.Quote(username) + `);
   inp.dispatchEvent(new Event('input', { bubbles: true }));
   inp.dispatchEvent(new Event('change', { bubbles: true }));
  }
 }
 const buttons = document.querySelectorAll('button, [role="button"], input[type="submit"]');
 for (const btn of buttons) {
  const text = (btn.textContent || btn.value || '').toLowerCase();
  if (text.includes('登录') || text.includes('登錄') || text.includes('sign in')) {
   btn.click(); return 'clicked';
  }
 }
 return 'no_button';
})()`
}
