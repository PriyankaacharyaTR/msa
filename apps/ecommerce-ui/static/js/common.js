export const $ = (selector, parent = document) => parent.querySelector(selector);
export const page = $('#store');
export const params = new URLSearchParams(location.search);
export const icon = name => `<svg class="ic" aria-hidden="true"><use href="#i-${name}"/></svg>`;
export const esc = value => String(value ?? '').replace(/[&<>"']/g, c =>
  ({'&':'&amp;', '<':'&lt;', '>':'&gt;', '"':'&quot;', "'":'&#39;'}[c]));
export const money = value => '$' + Number(value).toFixed(2);
export const discount = p => Math.round(100 - p.price * 100 / p.list_price);
export const image = (p, lazy = true) => `<img src="${esc(p.image)}" alt="${esc(p.name)}" ${lazy ? 'loading="lazy"' : ''} width="310" height="310">`;
export const price = p => `<div class="price"><strong>${money(p.price)}</strong> <s>${money(p.list_price)}</s></div>`;
export const rating = p => `<span class="rating">${icon('star')} ${p.rating.toFixed(1)} <span>(${p.reviews.toLocaleString('en-US')})</span></span>`;
export const empty = (symbol, title, message, href = '/shop', action = 'Continue shopping') =>
  `<section class="empty">${icon(symbol)}<h1>${esc(title)}</h1><p>${esc(message)}</p><a class="btn btn-primary" href="${href}">${action} ${icon('arrow')}</a></section>`;

let timer;
export function notify(text, href, label) {
  const el = $('#notice');
  clearTimeout(timer);
  el.textContent = text;
  if (href) {
    const link = document.createElement('a');
    link.href = href;
    link.textContent = label;
    el.append(link);
  }
  el.hidden = false;
  timer = setTimeout(() => { el.hidden = true; }, 4300);
}

export async function api(path, body) {
  const res = await fetch('/api/' + path, body ? {method:'POST', body} : {});
  const data = await res.json();
  if (!res.ok) throw new Error(data.message || 'Service unavailable. Please try again.');
  return data;
}

export function read(key, fallback, storage = localStorage) {
  try { return JSON.parse(storage.getItem('se:' + key)) ?? fallback; }
  catch { return fallback; }
}
export function save(key, value, storage = localStorage) {
  try { storage.setItem('se:' + key, JSON.stringify(value)); }
  catch { notify('Enable browser storage to save your shopping progress.'); }
}

export const state = {
  products: [], users: [], user: read('user', ''), cart: read('cart', []),
  wishlist: read('wishlist', []), recent: read('recent', [])
};
export const find = id => state.products.find(p => p.id === id);
export const active = () => state.users.find(u => u.id === state.user);
export function refreshHeader() {
  $('#cart-count').textContent = state.cart.reduce((total,line) => total + line.qty, 0);
  $('#saved-count').hidden = !state.wishlist.length;
  $('#saved-count').textContent = state.wishlist.length;
  $('#cart-count').parentElement.setAttribute('aria-label', 'Cart, ' + $('#cart-count').textContent + ' items');
  $('#saved-count').parentElement.setAttribute('aria-label', 'Wishlist, ' + state.wishlist.length + ' items');
  $('#account span').textContent = active()?.name.split(' ')[0] || 'Account';
  document.querySelectorAll('[data-save]').forEach(b => {
    b.setAttribute('aria-pressed', state.wishlist.includes(b.dataset.save));
  });
}

export function favorite(p) {
  return `<button type="button" class="favorite" aria-label="Save ${esc(p.name)} to wishlist" data-save="${p.id}" aria-pressed="${state.wishlist.includes(p.id)}">${icon('heart')}</button>`;
}

export function quantity(value, max) {
  return `<div class="quantity"><button type="button" aria-label="Decrease quantity" data-delta="-1" ${value <= 1 ? 'disabled' : ''}>${icon('minus')}</button><output>${value}</output><button type="button" aria-label="Increase quantity" data-delta="1" ${value >= max ? 'disabled' : ''}>${icon('plus')}</button></div>`;
}

export function addItem(p, qty = 1, size = '') {
  if (!p || !p.stock) return false;
  if (p.sizes?.length && !size) {
    location.href = '/product/' + p.id;
    return false;
  }
  const used = state.cart.filter(x => x.id === p.id).reduce((n,x) => n + x.qty, 0);
  if (used + qty > p.stock) {
    notify('Only ' + p.stock + ' available, including items in your cart.', '/cart', 'View cart');
    return false;
  }
  const line = state.cart.find(x => x.id === p.id && x.size === size);
  if (line) line.qty += qty;
  else state.cart.push({id:p.id, qty, size});
  save('cart', state.cart);
  refreshHeader();
  notify(p.name + ' added to cart', '/cart', 'View cart');
  return true;
}
