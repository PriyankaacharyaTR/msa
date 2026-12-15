import { $, page, params, state, find, active, quantity, image, money, esc, icon, empty, api, read, save, refreshHeader } from './common.js';

function options(selected) {
  return state.users.map(u => `<option value="${esc(u.id)}" ${selected===u.id?'selected':''}>${esc(u.name)} · ${esc(u.email)}</option>`).join('');
}

function delivery(direct) {
  const user = active() || state.users[0];
  const link = '/users?next='+(direct?'buy':'cart');
  return `<fieldset class="panel fields">
    <h2>${icon('user')} Account</h2>
    <label>Shopper<select name="user_id" required>${options(user?.id)}</select></label>
    <a href="${link}" class="text-btn">Create a new profile</a>
    <h2>${icon('pin')} Delivery details</h2>
    <label>Recipient name<input name="name" required maxlength="100" autocomplete="shipping name" value="${esc(user?.name)}"></label>
    <label>Street address<input name="address" required maxlength="150" autocomplete="shipping street-address"></label>
    <div class="pair">
      <label>City<input name="city" required maxlength="80" autocomplete="shipping address-level2"></label>
      <label>Postal code<input name="postal" required maxlength="20" autocomplete="shipping postal-code"></label>
    </div>
    <label>Country<input name="country" required maxlength="80" autocomplete="shipping country-name"></label>
    <p class="row">${icon('truck')} Standard delivery · Free</p>
    <h2>Payment</h2><p>Simulated payment. Use sample delivery details. No money will be charged.</p>
  </fieldset>`;
}

function lineItem(line,index,checkout,lines) {
  const p = find(line.id);
  const other = lines.reduce((sum,x) => sum + (x!==line && x.id===line.id ? x.qty : 0),0);
  const max = Math.min(100,(p?.stock || 0)-other);
  const stock = line.qty > max;
  return `<article class="line" data-index="${index}">
    ${p?`<a class="thumbnail" href="/product/${p.id}">${image(p)}</a>`:''}
    <div class="line-copy">
      <strong>${p?`<a href="/product/${p.id}">${esc(p.name)}</a>`:'Unavailable item'}</strong>
      <p>${esc(p?.brand)} ${line.size?' · Size '+esc(line.size):''} ${checkout?' · Qty '+line.qty:''}</p>
      ${stock?'<p class="error">Insufficient stock</p>':''}
      ${checkout?'':`<div class="row">${quantity(line.qty,max)}<button type="button" class="text-btn" data-remove>Remove</button></div>`}
    </div>
    <strong class="push">${p?money(p.price*line.qty):''}</strong>
  </article>`;
}

export function basket(checkout=false) {
  const direct = checkout && params.get('buy')==='1';
  const lines = direct ? read('direct',[],sessionStorage) : state.cart.map(line => ({...line}));
  if (!lines.length) {
    page.innerHTML = empty('cart',direct?'No item selected':'Your cart is empty','Explore the collection to find your next favorite.');
    return;
  }
  let total = 0, retail = 0, count = 0;
  const quantities = new Map();
  for (const line of lines) {
    const p = find(line.id);
    count += line.qty;
    total += Math.round((p?.price || 0)*100)*line.qty;
    retail += Math.round((p?.list_price || 0)*100)*line.qty;
    quantities.set(line.id,(quantities.get(line.id)||0)+line.qty);
  }
  const invalid = [...quantities].some(([id,n]) => !find(id) || n > find(id).stock);
  const items = lines.map((line,i)=>lineItem(line,i,checkout,lines)).join('');
  const back = direct ? '/product/'+encodeURIComponent(lines[0].id) : '/cart';
  page.innerHTML = `<div class="crumb"><a href="${checkout?back:'/shop'}">← ${checkout?'Back to '+(direct?'product':'cart'):'Continue shopping'}</a></div>
    <h1>${checkout?'Checkout':'Shopping cart'}</h1>
    <form class="columns" id="basket">
      ${checkout ? delivery(direct) : `<div class="panel">${items}</div>`}
      <aside class="panel summary"><h2>Order summary</h2>
        ${checkout?items:''}
        <div class="between"><span>Subtotal (${count} ${count===1?'item':'items'})</span>${money(retail/100)}</div>
        <div class="between savings"><span>Discount</span>−${money((retail-total)/100)}</div>
        <div class="between"><span>Delivery</span>Free</div>
        <div class="between total"><strong>Total</strong><strong>${money(total/100)}</strong></div>
        ${checkout && lines.length>1?'<p>Each item line will be placed as a separate order.</p>':''}
        ${invalid ? `<p class="error">Update unavailable items before checkout.</p>${checkout?`<a href="${back}">Review items</a>`:''}` :
          checkout?`<button class="btn btn-orange" ${!state.users.length?'disabled':''}>Place order · ${money(total/100)}</button>`:
          `<a class="btn btn-primary" href="/checkout">Checkout ${icon('arrow')}</a>`}
        <div role="alert" class="error"></div>
      </aside>
    </form>`;
  const form = $('#basket');
  if (!checkout) {
    form.onclick = e => {
      const btn = e.target.closest('[data-delta],[data-remove]');
      if (!btn) return;
      const index = Number(btn.closest('[data-index]').dataset.index);
      if (btn.hasAttribute('data-remove')) state.cart.splice(index,1);
      else state.cart[index].qty += Number(btn.dataset.delta);
      save('cart',state.cart);
      refreshHeader();
      basket();
      $(`[data-index="${index}"] button:not(:disabled)`)?.focus({preventScroll:true});
    };
    return;
  }
  form.elements.user_id.onchange = () => {
    form.elements.name.value = state.users.find(u => u.id===form.elements.user_id.value).name;
  };
  form.onsubmit = async e => {
    e.preventDefault();
    const button = $('button',form);
    if (!button || button.disabled || invalid) return;
    const data = new FormData(form);
    for (const [name,value] of data) {
      if (!value.trim()) {
        const field = form.elements[name];
        field.setCustomValidity('Complete this field.');
        field.oninput = () => field.setCustomValidity('');
        field.reportValidity();
        return;
      }
    }
    button.disabled = true;
    $('fieldset',form).disabled = true;
    data.set('checkout','1');
    state.user = data.get('user_id');
    save('user',state.user);
    const confirmed = [];
    try {
      for (const [i,line] of lines.entries()) {
        if (!direct && JSON.stringify(read('cart',[])) !== JSON.stringify(lines.slice(i))) {
          throw new Error('Your cart changed in another tab.');
        }
        button.textContent = 'Placing order '+(i+1)+' of '+lines.length+'…';
        data.set('product_id',line.id);
        data.set('size',line.size);
        data.set('quantity',line.qty);
        data.set('amount',(find(line.id).price*line.qty).toFixed(2));
        const result = await api('order',data);
        confirmed.push(result);
        save('receipt',confirmed,sessionStorage);
        if (direct) save('direct',[],sessionStorage);
        else {
          const purchased = state.cart.find(x => x.id===line.id && x.size===line.size);
          if (purchased) purchased.qty -= line.qty;
          state.cart = state.cart.filter(x => x.qty > 0);
          save('cart',state.cart);
        }
        refreshHeader();
      }
      location.replace('/confirmation');
    } catch (error) {
      button.textContent = 'Checkout stopped';
      button.scrollIntoView({block:'center'});
      $('[role="alert"]',form).innerHTML = `${confirmed.length ? confirmed.length+' confirmed. ':''}${esc(error.message)}
        <a href="/orders?user_id=${encodeURIComponent(state.user)}">Check orders</a> before retrying.
        <a href="${back}">Review ${direct?'product':'cart'}</a>`;
    }
  };
}

function orderRow(o,payment) {
  const p = find(o.product_id);
  const shopper = state.users.find(u => u.id===o.user_id);
  const trace = o.trace_id ? `<a class="text-btn" href="http://localhost:8085/traces?trace_id=${encodeURIComponent(o.trace_id)}" target="_blank" rel="noopener">View trace ↗</a>` : '';
  return `<article class="panel order">
    <div class="between"><span>${esc(o.id)} · ${new Date(o.created_at).toLocaleString()} · ${esc(shopper?.name||o.user_id)}</span>
      <span class="status-${esc(o.status)}">${esc(o.status)}</span></div>
    <div class="line">
      ${p?`<a href="/product/${p.id}" class="thumbnail">${image(p)}</a>`:''}
      <div class="line-copy"><strong>${esc(p?.name||o.product_id)}</strong>
        <p>Qty ${o.quantity} ${o.size?' · Size '+esc(o.size):''}</p>
        ${payment ? `<p>Payment ${esc(payment.payment_id)} · ${esc(payment.status)}</p>`:''}
      </div><strong class="push">${money(o.total_price)}</strong>
    </div>
    <div class="between">${trace}${p?`<a class="text-btn push" href="/product/${p.id}">${p.stock?'Shop again':'View product'} →</a>`:''}</div>
  </article>`;
}

export function receipt() {
  const results = read('receipt',[],sessionStorage);
  if (!results.length) {
    page.innerHTML = empty('box','No recent confirmation','Find past purchases in your order history.','/orders','View orders');
    return;
  }
  const total = results.reduce((sum,r) => sum+r.order.total_price,0);
  page.innerHTML = `<section class="history"><div class="success">${icon('check')}<h1>Order confirmed</h1>
    <p>Thank you for shopping with us. Your order total is ${money(total)}.</p>
    <div class="row"><a class="btn btn-primary" href="/orders?user_id=${encodeURIComponent(results[0].order.user_id)}">View orders</a>
    <a class="btn btn-ghost" href="/shop">Continue shopping</a></div></div>
    ${results.map(r=>orderRow(r.order,r.payment)).join('')}</section>`;
}

export async function historyPage() {
  const id = params.get('user_id') ?? active()?.id ?? '';
  const orders = await api('orders?user_id='+encodeURIComponent(id));
  page.innerHTML = `<section class="history"><div class="between">
    <h1>Order history</h1>
    <select aria-label="Filter by shopper" id="shopper"><option value="">All profiles</option>${options(id)}</select>
    </div>${orders?.length ? orders.map(o => orderRow(o)).join('') : empty('box','No orders yet','Orders for this selection will appear here.')}</section>`;
  $('#shopper').onchange = e => location.assign('/orders?user_id='+encodeURIComponent(e.target.value));
}
