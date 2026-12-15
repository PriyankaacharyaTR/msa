import { $, page, state, esc, icon, notify, empty, api, find, save, read, active, addItem, refreshHeader } from './common.js';
import { header, home, search, wishlist, product } from './catalog.js';
import { basket, historyPage, receipt } from './checkout.js';

const route = location.pathname;
function accounts() {
  const next = {cart:'/checkout',buy:'/checkout?buy=1'}[new URLSearchParams(location.search).get('next')];
  function choose(id) {
    state.user = id;
    save('user', id);
    refreshHeader();
    if (typeof next === 'string') location.assign(next);
    else {
      accounts();
      notify('Shopping as ' + active().name, '/shop', 'Shop now');
    }
  }
  page.innerHTML = `<h1>My account</h1>
    <p class="sub">Choose a shopper profile or create one. These demo profiles are shared. Your wishlist and cart stay on this device.</p>
    <section class="columns">
      <div class="panel"><h2>Shopper profiles</h2>
        ${state.users.map(u => `<div class="profile">
          <span class="avatar">${esc(u.name.slice(0,1).toUpperCase())}</span>
          <div><strong>${esc(u.name)}</strong><p>${esc(u.email)}</p><a class="text-btn" href="/orders?user_id=${encodeURIComponent(u.id)}">View orders</a></div>
          <button class="btn btn-ghost push" data-user="${esc(u.id)}" ${state.user===u.id&&!next?'disabled':''}>${state.user===u.id ? (next?'Continue':'Active') : 'Select'}</button>
        </div>`).join('') || '<p>Create your first profile to get started.</p>'}
      </div>
      <form class="panel fields" id="create">
        <h2>Create a profile</h2>
        <label>Full name<input name="name" autocomplete="name" maxlength="100" required pattern=".*\\S.*"></label>
        <label>Email address<input name="email" type="email" autocomplete="email" maxlength="254" required></label>
        <button class="btn btn-primary">Create profile ${icon('arrow')}</button>
        <div class="error" role="alert"></div>
      </form>
    </section>`;
  page.querySelectorAll('[data-user]').forEach(b => b.onclick = () => choose(b.dataset.user));
  $('#create').onsubmit = async e => {
    e.preventDefault();
    const form = e.currentTarget;
    const button = $('button',form);
    button.disabled = true;
    button.textContent = 'Creating…';
    try {
      const u = await api('users',new FormData(form));
      state.users.push(u);
      choose(u.id);
    } catch (error) {
      $('.error',form).textContent = error.message;
      button.disabled = false;
      button.textContent = 'Create profile';
    }
  };
}

document.addEventListener('click',e => {
  const button = e.target.closest('[data-add],[data-save]');
  if (!button) return;
  if (button.dataset.add) return addItem(find(button.dataset.add));
  const id = button.dataset.save;
  const remove = state.wishlist.includes(id);
  state.wishlist = remove ? state.wishlist.filter(v => v !== id) : [id,...state.wishlist];
  save('wishlist',state.wishlist);
  if (route === '/wishlist') wishlist();
  refreshHeader();
  notify(remove ? 'Removed from wishlist' : 'Saved to wishlist','/wishlist','View wishlist');
});

async function start() {
  refreshHeader();
  header();
  const users = api('users').then(data => {
    state.users = data || [];
    refreshHeader();
  }).catch(error => error);
  try {
    state.products = await api('products') || [];
  } catch (error) {
    if (page && !['/users','/orders','/confirmation'].includes(route)) throw error;
  }
  if (!page) return;
  if (['/users','/checkout','/orders','/confirmation'].includes(route)) {
    const userError = await users;
    if (userError && ['/users','/checkout'].includes(route)) throw userError;
  }
  if (!['/users','/orders','/confirmation'].includes(route) && !state.products.length)
    throw new Error('No products available right now.');
  const views = {'/shop':home, '/search':search, '/wishlist':wishlist, '/users':accounts,
    '/cart':basket, '/checkout':() => basket(true), '/orders':historyPage, '/confirmation':receipt};
  if (views[route]) {
    if (route !== '/shop') document.title = route[1].toUpperCase()+route.slice(2)+' | ShopEngine';
    await views[route]();
  } else product(route.slice('/product/'.length));
}

window.addEventListener('pageshow',e => { if (e.persisted && page) location.reload(); });
window.addEventListener('storage',e => {
  if (!['se:cart','se:wishlist','se:user'].includes(e.key)) return;
  if (route === '/cart' || route === '/wishlist' || route === '/users') return location.reload();
  state.cart = read('cart',[]);
  state.wishlist = read('wishlist',[]);
  state.user = read('user','');
  refreshHeader();
});
start().catch(error => {
  if (page) page.innerHTML = empty('bag','Unable to load this page',error.message,esc(location.pathname+location.search),'Try again');
});
