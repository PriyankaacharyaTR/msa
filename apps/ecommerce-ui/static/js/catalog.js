import { $, page, params, state, esc, icon, image, rating, price, discount, favorite, empty, find, save, quantity, addItem } from './common.js';

const covers = {Electronics:18, Fashion:11, Footwear:17, Watches:6, Bags:15, Beauty:23, Home:10, Sports:30};
const collections = {deals:"Today's deals", best:'Bestsellers', new:'New arrivals', trending:'Trending now', featured:'Featured picks', recommended:'Recommended for you'};
const curate = ids => ids.map(id => find('p-' + id)).filter(Boolean);
const categoryLink = name => '/search?category=' + encodeURIComponent(name);

function selection(key) {
  const items = [...state.products];
  if (key === 'deals') return items.filter(p => discount(p) >= 30).sort((a,b) => discount(b)-discount(a));
  if (key === 'best') return items.sort((a,b) => b.reviews-a.reviews).slice(0,12);
  if (key === 'new') return items.sort((a,b) => Number(b.id.slice(2))-Number(a.id.slice(2))).slice(0,12);
  if (key === 'featured') return curate([1,5,8,19,22,29,31,9,17,24]);
  if (key === 'trending') return curate([18,5,6,19,8,11,22,14,2,23,7,32,9,15,24]);
  if (key === 'recommended') {
    const interests = new Set([...state.wishlist, ...state.cart.map(x => x.id), ...state.recent.slice(0,4)]
      .map(id => find(id)?.category));
    const score = p => p.rating + (interests.has(p.category) ? 2 : 0) - (state.recent.includes(p.id) ? 1 : 0);
    return items.filter(p => p.stock).sort((a,b) => score(b)-score(a));
  }
  return items;
}

function matches(p, query) {
  const index = [p.name,p.brand,p.category,p.description].join(' ').toLowerCase();
  return query.toLowerCase().trim().split(/\s+/).every(word => index.includes(word));
}

export function header() {
  const names = Object.keys(covers);
  const menu = $('#category-menu'), toggle = $('#categories');
  menu.innerHTML = '<a href="/search">Shop all products</a>' + names.map(name =>
    `<a href="${categoryLink(name)}">${name} ${icon('right')}</a>`).join('') +
    '<div class="mobile-links"><a href="/orders">Orders</a><a href="/simulate">Simulate</a>' +
    '<a href="http://localhost:8085" target="_blank" rel="noopener">Observability ↗</a></div>';
  const input = $('#query'), suggestions = $('#suggestions');
  input.value = params.get('q') || '';
  const display = (el, control, open) => {
    el.hidden = !open;
    control.setAttribute('aria-expanded', open);
  };
  toggle.onclick = () => display(menu, toggle, menu.hidden);
  let current = -1;
  function suggest() {
    current = -1;
    input.removeAttribute('aria-activedescendant');
    const q = input.value.trim();
    const choices = q ? state.products.filter(p => matches(p,q)).slice(0,6) : [];
    suggestions.innerHTML = choices.map((p,i) =>
      `<a role="option" id="suggest-${i}" href="/product/${p.id}">${image(p)} ${esc(p.name)}<small>${esc(p.brand)}</small></a>`).join('');
    display(suggestions,input,choices.length > 0);
  }
  input.oninput = input.onfocus = suggest;
  input.onkeydown = e => {
    if (suggestions.hidden) return;
    if (e.key === 'Enter' && current >= 0) {
      e.preventDefault();
      suggestions.children[current].click();
    }
    if (!['ArrowUp','ArrowDown'].includes(e.key)) return;
    e.preventDefault();
    const options = suggestions.children;
    if (current < 0 && e.key === 'ArrowUp') current = 0;
    current = (current + (e.key === 'ArrowUp' ? -1 : 1) + options.length) % options.length;
    [...options].forEach((option,i) => option.setAttribute('aria-selected',i===current));
    input.setAttribute('aria-activedescendant',options[current].id);
    options[current].scrollIntoView({block:'nearest'});
  };
  function close(e) {
    if (!menu.contains(e.target) && !toggle.contains(e.target)) display(menu,toggle,false);
    if (!e.target.closest('.search')) display(suggestions,input,false);
  }
  document.addEventListener('click',close);
  document.addEventListener('focusin',close);
  document.addEventListener('keydown', e => {
    if (e.key !== 'Escape') return;
    if (!menu.hidden) toggle.focus();
    display(menu,toggle,false);
    display(suggestions,input,false);
  });
}

function card(p) {
  return `<article class="card">
    <a class="photo" href="/product/${p.id}" tabindex="-1" aria-hidden="true">${image(p)}
      <span class="offer">${p.stock ? discount(p)+'% off' : 'Sold out'}</span></a>
    ${favorite(p)}
    <div class="card-copy"><div class="brandline">${esc(p.brand)} ${rating(p)}</div>
      <a class="card-name" href="/product/${p.id}">${esc(p.name)}</a>
      <div class="between">${price(p)}
      <button class="add" aria-label="${p.sizes?.length ? 'Choose size for' : 'Add to cart'} ${esc(p.name)}" data-add="${p.id}" ${!p.stock?'disabled':''}>${icon('plus')}</button></div>
    </div></article>`;
}

function shelf(key, items = selection(key), title = collections[key]) {
  if (!items.length) return '';
  return `<section class="shelf">
    <div class="shelf-title"><h2>${key === 'trending' ? icon('trend') : ''}${title}</h2>
      <a href="${key.startsWith('/') ? key : '/search?collection='+key}">View all ${icon('arrow')}</a>
      <div class="pager"><button data-scroll="-1" aria-label="Previous ${title}" disabled>${icon('left')}</button>
        <button data-scroll="1" aria-label="Next ${title}">${icon('right')}</button></div>
    </div>
    <div class="rail">${items.slice(0,10).map(card).join('')}</div>
  </section>`;
}

function bindShelves() {
  for (const rail of page.querySelectorAll('.rail')) {
    const pager = $('.pager',rail.parentNode);
    const refresh = () => {
      pager.hidden = rail.scrollWidth <= rail.clientWidth + 1;
      pager.firstElementChild.disabled = rail.scrollLeft < 2;
      pager.lastElementChild.disabled = rail.scrollLeft + rail.clientWidth >= rail.scrollWidth-2;
    };
    pager.onclick = e => {
      const button = e.target.closest('button');
      if (button) rail.scrollBy({left:Number(button.dataset.scroll) * rail.clientWidth * .85});
    };
    rail.onscroll = refresh;
    new ResizeObserver(refresh).observe(rail);
    refresh();
  }
}

const slides = [
  ['The everyday sale', 'Up to 40% off', 'Fresh deals on tech, fashion and more.', 'Shop deals', '/search?collection=deals'],
  ['Sound essentials', 'In your element', 'Headphones, speakers and wireless earbuds.', 'Shop audio', '/search?q=Sona',18,24],
  ['Home collection', 'Make mornings yours', 'Bring the coffee shop to your kitchen.', 'Explore home', '/search?category=Home',29,22]
];

export function home() {
  const circles = Object.entries(covers).map(([name,id]) => {
    const p = find('p-'+id) || state.products.find(p => p.category === name);
    return p ? `<a href="${categoryLink(name)}"><span>${image(p,false)}</span>${name}</a>` : '';
  }).join('');
  page.innerHTML = `<section class="hero" aria-label="Promotions" aria-roledescription="carousel">
    <div class="campaign" aria-live="polite"></div>
    <button class="prev" aria-label="Previous promotion">${icon('left')}</button>
    <button class="next" aria-label="Next promotion">${icon('right')}</button>
    <div class="dots">${slides.map((s,i)=>`<button aria-label="${s[0]}" data-slide="${i}"></button>`).join('')}</div>
  </section>
  <nav class="category-strip" aria-label="Shop by category">${circles}</nav>
  ${shelf('trending')}
  <section class="promos" aria-label="Featured collections">
    <a href="/search?category=Fashion"><div><small>Style picks</small><h2>Everyday layers</h2>Shop fashion ${icon('arrow')}</div>${image(find('p-31'))}</a>
    <a href="/search?category=Home"><div><small>At home</small><h2>Kitchen favorites</h2>Shop home ${icon('arrow')}</div>${image(find('p-22'))}</a>
  </section>
  ${shelf('best')}${shelf('featured')}${shelf('recommended')}`;
  let index = 0;
  function showSlide(i) {
    index = (i + slides.length) % slides.length;
    const [tag,title,description,cta,url,id1,id2] = slides[index];
    $('.hero').dataset.index = index;
    $('.campaign').innerHTML = `<div class="hero-copy">
      <strong>${icon('bolt')} ${tag}</strong><h1>${title}</h1><p>${description}</p>
      <a href="${url}" class="btn btn-primary">${cta} ${icon('arrow')}</a></div>` +
      (index ? `<div class="hero-pair">${image(find('p-'+id1),false)}${image(find('p-'+id2),false)}</div>` :
        '<img class="hero-photo" src="/static/images/sale.jpg" alt="" fetchpriority="high">');
    document.querySelectorAll('[data-slide]').forEach((b,n) => b.setAttribute('aria-pressed',n===index));
  }
  $('.prev').onclick = () => showSlide(index-1);
  $('.next').onclick = () => showSlide(index+1);
  document.querySelectorAll('[data-slide]').forEach(b => b.onclick = () => showSlide(Number(b.dataset.slide)));
  showSlide(0);
  bindShelves();
}

export function search() {
  const name = params.get('collection');
  const query = params.get('q')?.trim() || '';
  const heading = query ? `Results for “${esc(query)}”` : (Object.hasOwn(collections,name) ? collections[name] : 'All products');
  const all = selection(name).filter(p => matches(p,query));
  const categories = [...new Set(all.map(p => p.category))].sort();
  const brands = [...new Set(all.map(p => p.brand))].sort();
  const options = list => list.map(v => `<option>${esc(v)}</option>`).join('');
  page.innerHTML = `<div class="crumb"><a href="/shop">Home</a> / Shop</div>
    <h1 id="results-title">${heading}</h1>
    <form id="filters">
      <label>Category<select name="category"><option value="">All categories</option>${options(categories)}</select></label>
      <label>Brand<select name="brand"><option value="">All brands</option>${options(brands)}</select></label>
      <label>Price<select name="max"><option value="">Any price</option><option value="50">Under $50</option><option value="100">Under $100</option><option value="150">Under $150</option></select></label>
      <label>Rating<select name="rating"><option value="">All ratings</option><option value="4.5">4.5 & up</option><option value="4.8">4.8 & up</option></select></label>
      <label class="check"><input type="checkbox" name="stock" value="1">In stock</label>
      <button type="reset" class="text-btn">Reset filters</button>
      <label class="push">Sort by<select name="sort"><option value="">Featured</option><option value="asc">Price, low to high</option><option value="desc">Price, high to low</option><option value="rating">Top rated</option><option value="popular">Most reviewed</option></select></label>
    </form>
    <p id="count" role="status"></p><div id="results"></div>`;
  const form = $('#filters');
  for (const control of form.elements) {
    if (!params.has(control.name)) continue;
    if (control.type === 'checkbox') control.checked = params.get(control.name)==='1';
    else control.value = params.get(control.name);
  }
  function filter() {
    const data = new FormData(form);
    const f = Object.fromEntries(data);
    if (!query && !name) $('#results-title').textContent = f.category || 'All products';
    const chosen = all.filter(p => (!f.category || p.category === f.category) && (!f.brand || p.brand === f.brand) &&
      (!f.max || p.price < Number(f.max)) && (!f.rating || p.rating >= Number(f.rating)) && (!f.stock || p.stock));
    const sort = {asc:(a,b)=>a.price-b.price, desc:(a,b)=>b.price-a.price, rating:(a,b)=>b.rating-a.rating, popular:(a,b)=>b.reviews-a.reviews};
    if (sort[f.sort]) chosen.sort(sort[f.sort]);
    const url = new URL(location.href);
    for (const key of ['category','brand','max','rating','stock','sort']) {
      if (f[key]) url.searchParams.set(key,f[key]);
      else url.searchParams.delete(key);
    }
    history.replaceState(null,'',url);
    $('#count').textContent = chosen.length + (chosen.length === 1 ? ' product' : ' products');
    $('#results').innerHTML = chosen.length ? `<div class="grid">${chosen.map(card).join('')}</div>` :
      empty('search','No matches found','Try a different search or reset your filters.','/search','Browse all');
  }
  form.onchange = filter;
  form.onreset = () => setTimeout(filter,0);
  filter();
}

export function wishlist() {
  const items = state.wishlist.map(find).filter(Boolean);
  page.innerHTML = items.length ? `<h1>Wishlist</h1><p class="sub">Saved on this device</p><div class="grid">${items.map(card).join('')}</div>` :
    empty('heart','Your wishlist is empty','Select the heart on a product to save it here.');
}

export function product(id) {
  const p = find(id);
  if (!p) { page.innerHTML = empty('search','Product unavailable','This product could not be found.'); return; }
  document.title = p.name + ' | ShopEngine';
  state.recent = [id, ...state.recent.filter(v => v !== id)].slice(0,12);
  save('recent',state.recent);
  const related = state.products.filter(x => x.category === p.category && x.id !== p.id);
  page.innerHTML = `<div class="crumb"><a href="/shop">Home</a> / <a href="${categoryLink(p.category)}">${esc(p.category)}</a> / ${esc(p.name)}</div>
    <section class="detail">
      <div class="photo">${image(p,false)}${favorite(p)}</div>
      <form id="product-form">
        <a class="maker" href="/search?brand=${encodeURIComponent(p.brand)}">${esc(p.brand)}</a>
        <h1>${esc(p.name)}</h1>${rating(p)}
        <div class="detail-price">${price(p)}<span class="offer">${discount(p)}% off</span></div>
        <p>${esc(p.description)}</p>
        ${p.sizes?.length ? `<fieldset class="sizes"><legend>Choose size ${p.category==='Footwear'?'(US)':''}</legend>${p.sizes.map(size=>`<label><input required type="radio" name="size" value="${esc(size)}"><span>${esc(size)}</span></label>`).join('')}</fieldset>` : ''}
        <div class="row stock">${p.stock ? quantity(1,p.stock) + ' ' + p.stock + ' in stock' : 'Out of stock'}</div>
        <div class="row buy"><button class="btn btn-primary" ${p.stock?'':'disabled'}>${icon('cart')} Add to cart</button>
        <button class="btn btn-orange" value="buy" ${p.stock?'':'disabled'}>Buy now</button></div>
        <p class="row">${icon('truck')} Free standard delivery</p>
      </form>
    </section>${shelf(categoryLink(p.category),related,'More in '+esc(p.category))}`;
  const form = $('#product-form');
  let qty = 1;
  form.onclick = e => {
    const button = e.target.closest('[data-delta]');
    if (!button) return;
    qty = Math.max(1, Math.min(qty + Number(button.dataset.delta), p.stock));
    $('.quantity',form).outerHTML = quantity(qty,p.stock);
  };
  form.onsubmit = e => {
    e.preventDefault();
    const size = new FormData(form).get('size') || '';
    if (e.submitter?.value==='buy') {
      save('direct',[{id:p.id,qty,size}],sessionStorage);
      location.assign('/checkout?buy=1');
    } else addItem(p,qty,size);
  };
  bindShelves();
}
