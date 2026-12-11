/* store.js — ShopEngine UI helpers */

// ── Order modal ───────────────────────────────────────────────
function openOrderModal(productId, price, name) {
  document.getElementById('modal-product-id').value = productId;
  document.getElementById('modal-amount').value = price;
  document.getElementById('modal-product-name').textContent = name;
  document.getElementById('modal-price-display').textContent = '$' + parseFloat(price).toFixed(2);
  document.getElementById('order-result').innerHTML = '';
  document.getElementById('order-modal').classList.add('open');
}

function closeModal() {
  document.getElementById('order-modal').classList.remove('open');
}

// Close modal on backdrop click
document.addEventListener('DOMContentLoaded', () => {
  document.getElementById('order-modal').addEventListener('click', function(e) {
    if (e.target === this) closeModal();
  });

  // ESC key closes modal
  document.addEventListener('keydown', e => {
    if (e.key === 'Escape') closeModal();
  });
});

// ── Form submit with fetch (for pages that don't use Datastar signals) ────────
document.addEventListener('DOMContentLoaded', () => {
  document.querySelectorAll('form[data-fetch-target]').forEach(form => {
    form.addEventListener('submit', async e => {
      e.preventDefault();
      const target = document.getElementById(form.dataset.fetchTarget);
      const submitBtn = form.querySelector('[type=submit]');
      if (submitBtn) { submitBtn.disabled = true; submitBtn.textContent = '⏳ Processing…'; }

      try {
        const resp = await fetch(form.action || form.dataset.action, {
          method: 'POST',
          body: new FormData(form),
        });
        const html = await resp.text();
        if (target) target.innerHTML = html;

        // Auto-close modal on success
        if (html.includes('toast-success') && form.closest('#order-modal')) {
          setTimeout(closeModal, 2000);
          // Reload orders page data if visible
          const qtyInput = form.querySelector('[name=quantity]');
          if (qtyInput) qtyInput.value = 1;
        }
      } catch (err) {
        if (target) target.innerHTML = `<div class="toast toast-error">❌ ${err.message}</div>`;
      } finally {
        if (submitBtn) { submitBtn.disabled = false; submitBtn.textContent = submitBtn.dataset.origText || 'Submit'; }
      }
    });
    // Store original button text
    const btn = form.querySelector('[type=submit]');
    if (btn) btn.dataset.origText = btn.textContent;
  });
});

// ── Datastar fallback submit handler ─────────────────────────
// Handles forms with data-on-submit that target a result div
document.addEventListener('DOMContentLoaded', () => {
  document.querySelectorAll('form[data-on-submit]').forEach(form => {
    // Only attach if Datastar hasn't already handled it
    if (form.dataset.dsAttached) return;
    form.dataset.dsAttached = '1';

    form.addEventListener('submit', async e => {
      e.preventDefault();

      const action = form.action || window.location.href;
      const submitBtn = form.querySelector('[type=submit]');
      const origText = submitBtn ? submitBtn.textContent : '';
      if (submitBtn) { submitBtn.disabled = true; submitBtn.textContent = '⏳…'; }

      // Find closest result target
      const resultId = form.dataset.resultTarget || 'sim-result';
      const resultEl = document.getElementById(resultId)
        || form.closest('.sim-card')?.querySelector('.toast-zone')
        || form.previousElementSibling
        || document.getElementById('sim-result')
        || document.getElementById('order-result');

      try {
        const resp = await fetch('/api/' + (form.dataset.endpoint || extractEndpoint(form.dataset.onSubmit)), {
          method: 'POST',
          body: new FormData(form),
        });
        const html = await resp.text();
        if (resultEl) {
          resultEl.innerHTML = html;
          // Auto-clear after 8s
          setTimeout(() => { if (resultEl) resultEl.innerHTML = ''; }, 8000);
        }
        if (html.includes('toast-success') && form.closest('#order-modal')) {
          setTimeout(closeModal, 2200);
        }
      } catch (err) {
        if (resultEl) resultEl.innerHTML = `<div class="toast toast-error">❌ ${err.message}</div>`;
      } finally {
        if (submitBtn) { submitBtn.disabled = false; submitBtn.textContent = origText; }
      }
    });
  });
});

function extractEndpoint(dataOnSubmit) {
  // Extract path from @post('/api/order', ...) → 'order'
  const m = dataOnSubmit && dataOnSubmit.match(/@post\(['"]\/api\/([^'"]+)['"]/);
  return m ? m[1] : 'order';
}
