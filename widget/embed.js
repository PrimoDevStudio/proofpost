/*
 * ProofPost embed. Usage:
 *   <div data-proofpost="WIDGET_TOKEN"></div>
 *   <script src="https://your-proofpost/embed.js" async></script>
 *
 * Renders inside a shadow root so the host page's CSS cannot break it, and
 * it cannot break the host page.
 */
(function () {
  'use strict';

  if (window.ProofPost && window.ProofPost.version) return;

  var script = document.currentScript;
  var BASE = (function () {
    var src = script && script.src;
    if (!src) {
      var tags = document.querySelectorAll('script[src*="/embed.js"]');
      src = tags.length ? tags[tags.length - 1].src : '';
    }
    return src ? src.replace(/\/embed\.js(\?.*)?$/, '') : '';
  })();

  var FONTS = {
    system: 'ui-sans-serif, system-ui, -apple-system, "Segoe UI", Roboto, sans-serif',
    serif: 'Georgia, "Iowan Old Style", "Times New Roman", serif',
    inherit: 'inherit',
  };

  var STAR = 'M12 3l2.8 5.7 6.2.9-4.5 4.4 1 6.2L12 17.3 6.5 20.2l1-6.2L3 9.6l6.2-.9z';

  function el(tag, cls, text) {
    var n = document.createElement(tag);
    if (cls) n.className = cls;
    if (text != null) n.textContent = text;
    return n;
  }

  function svg(path, size, fill) {
    var ns = 'http://www.w3.org/2000/svg';
    var s = document.createElementNS(ns, 'svg');
    s.setAttribute('width', size);
    s.setAttribute('height', size);
    s.setAttribute('viewBox', '0 0 24 24');
    s.setAttribute('aria-hidden', 'true');
    var p = document.createElementNS(ns, 'path');
    p.setAttribute('d', path);
    p.setAttribute('fill', fill || 'currentColor');
    s.appendChild(p);
    return s;
  }

  // Picks dark or light text for a background so highlight cards stay readable.
  function onColor(hex, dark, light) {
    var h = hex.replace('#', '');
    if (h.length === 3) h = h[0] + h[0] + h[1] + h[1] + h[2] + h[2];
    var rgb = [0, 2, 4].map(function (i) {
      var c = parseInt(h.substr(i, 2), 16) / 255;
      return c <= 0.03928 ? c / 12.92 : Math.pow((c + 0.055) / 1.055, 2.4);
    });
    var lum = 0.2126 * rgb[0] + 0.7152 * rgb[1] + 0.0722 * rgb[2];
    return lum > 0.4 ? dark : light;
  }

  function duration(s) {
    var m = Math.floor(s / 60);
    var r = s % 60;
    return m + ':' + (r < 10 ? '0' : '') + r;
  }

  function css(st) {
    return [
      ':host{all:initial;display:block}',
      '*{box-sizing:border-box}',
      '.pp{background:' + st.background + ';color:' + st.text + ';font-family:' + (FONTS[st.font] || FONTS.system) + ';font-size:15px;line-height:1.5;padding:48px 24px;-webkit-font-smoothing:antialiased}',
      '.pp.compact{padding:24px}',
      '.inner{max-width:1160px;margin:0 auto;display:flex;flex-direction:column;gap:28px}',
      '.head{display:flex;justify-content:space-between;align-items:flex-end;flex-wrap:wrap;gap:16px}',
      '.eyebrow{margin:0;color:' + st.muted + ';font-size:14px}',
      'h2{margin:6px 0 0;font-size:clamp(26px,4vw,40px);line-height:1.1;letter-spacing:-0.02em;font-weight:700}',
      '.avg{display:flex;align-items:center;gap:10px}',
      '.avg b{font-size:32px;font-weight:700;line-height:1}',
      '.avg span{color:' + st.muted + ';font-size:14px;line-height:1.3}',
      '.grid{display:grid;gap:18px;align-items:stretch}',
      '.col{display:flex;flex-direction:column;gap:18px;min-width:0}',
      'figure{margin:0;background:' + st.card + ';border-radius:' + st.radius + 'px;padding:22px;display:flex;flex-direction:column;justify-content:space-between;gap:14px;min-width:0}',
      'blockquote{margin:0;white-space:pre-line;overflow-wrap:anywhere}',
      '.big blockquote{font-size:clamp(18px,2.2vw,24px);line-height:1.35;font-weight:600}',
      '.short blockquote{font-weight:600}',
      'figcaption{font-size:13.5px;color:' + st.muted + ';display:flex;flex-direction:column;gap:2px}',
      'figcaption .who{font-weight:600;color:inherit}',
      '.hl figcaption{color:inherit;opacity:.85}',
      '.stars{display:flex;gap:2px;color:#f2b134}',
      '.stars .off{color:currentColor;opacity:.25}',
      '.video{padding:0;overflow:hidden}',
      '.media{position:relative;flex:1 1 auto;min-height:260px;background:#c8b9a3 center/cover no-repeat;display:flex;align-items:center;justify-content:center}',
      '.media video{position:absolute;inset:0;width:100%;height:100%;object-fit:cover;background:#000}',
      '.play{width:60px;height:60px;border-radius:30px;border:0;background:#fff;color:#1a1917;display:flex;align-items:center;justify-content:center;cursor:pointer;box-shadow:0 2px 10px rgba(0,0,0,.15)}',
      '.play:focus-visible,.nav:focus-visible{outline:3px solid ' + st.text + ';outline-offset:2px}',
      '.len{position:absolute;right:12px;bottom:12px;font-size:12.5px;background:rgba(26,25,23,.7);color:#fff;border-radius:6px;padding:3px 8px}',
      '.video figcaption{padding:14px 18px}',
      '.note{margin:0;text-align:center;font-size:12.5px;color:' + st.muted + '}',
      '.track{display:flex;gap:18px;overflow-x:auto;scroll-snap-type:x mandatory;scrollbar-width:none;padding-bottom:4px}',
      '.track::-webkit-scrollbar{display:none}',
      '.track figure{flex:0 0 min(320px,85%);scroll-snap-align:start}',
      '.track .media{min-height:220px}',
      '.navs{display:flex;gap:8px}',
      '.nav{width:40px;height:40px;border-radius:20px;border:1px solid ' + st.muted + '55;background:transparent;color:inherit;cursor:pointer;display:flex;align-items:center;justify-content:center}',
      '.nav:disabled{opacity:.35;cursor:default}',
      '.single figure{max-width:640px}',
      '.empty{color:' + st.muted + ';text-align:center;padding:24px 0}',
      '@media (prefers-reduced-motion:no-preference){.single figure{transition:opacity .4s}}',
    ].join('\n');
  }

  // Rough height of a card, used to balance the masonry columns.
  function weight(item) {
    if (item.kind === 'video') return 9;
    var len = (item.body || '').length;
    return 2 + len / 45 + (item.featured ? 2 : 0);
  }

  function isShort(item) {
    return item.kind === 'text' && (item.body || '').length <= 60;
  }

  function stars(n) {
    var wrap = el('div', 'stars');
    wrap.setAttribute('role', 'img');
    wrap.setAttribute('aria-label', n + ' out of 5 stars');
    for (var i = 1; i <= 5; i++) {
      var s = svg(STAR, 14);
      if (i > n) s.setAttribute('class', 'off');
      wrap.appendChild(s);
    }
    return wrap;
  }

  function caption(item) {
    var cap = el('figcaption');
    var who = el('span', 'who', item.name + (item.location ? ', ' + item.location : ''));
    cap.appendChild(who);
    if (item.kind === 'video' && item.body) cap.appendChild(el('span', null, item.body));
    return cap;
  }

  function card(item, feed, opts) {
    var st = feed.settings;
    if (item.kind === 'video') return videoCard(item, feed);

    var fig = el('figure');
    var hl = opts.highlight;
    if (hl) {
      fig.classList.add('hl');
      fig.style.background = hl;
      fig.style.color = onColor(hl, '#1a1917', '#ffffff');
    }
    if (item.featured) fig.classList.add('big');
    else if (isShort(item)) fig.classList.add('short');

    var top = el('div');
    top.style.display = 'flex';
    top.style.flexDirection = 'column';
    top.style.gap = '10px';
    if (st.showRating && item.rating) top.appendChild(stars(item.rating));
    var q = el('blockquote', null, hl || item.featured ? '“' + item.body + '”' : item.body);
    top.appendChild(q);
    fig.appendChild(top);
    fig.appendChild(caption(item));
    return fig;
  }

  function videoCard(item, feed) {
    var fig = el('figure', 'video');
    var media = el('div', 'media');
    if (item.poster) media.style.backgroundImage = 'url("' + feed.media + encodeURIComponent(item.poster) + '")';
    var play = el('button', 'play');
    play.type = 'button';
    play.setAttribute('aria-label', 'Play video from ' + item.name);
    play.appendChild(svg('M7 4v16l13-8z', 20));
    media.appendChild(play);
    if (item.seconds) media.appendChild(el('span', 'len', duration(item.seconds)));
    play.addEventListener('click', function () {
      var v = el('video');
      v.src = feed.media + encodeURIComponent(item.video);
      v.controls = true;
      v.playsInline = true;
      v.autoplay = true;
      if (item.poster) v.poster = feed.media + encodeURIComponent(item.poster);
      media.textContent = '';
      media.appendChild(v);
      v.focus();
    });
    fig.appendChild(media);
    fig.appendChild(caption(item));
    return fig;
  }

  function header(feed, root) {
    var st = feed.settings;
    if (!st.heading && !st.showAverage) return;
    var head = el('div', 'head');
    var left = el('div');
    var eyebrow = st.eyebrow || [feed.business, feed.location].filter(Boolean).join(', ');
    if (st.heading) {
      if (eyebrow) left.appendChild(el('p', 'eyebrow', eyebrow));
      left.appendChild(el('h2', null, st.heading));
    }
    head.appendChild(left);
    if (st.showAverage && feed.rated > 0) {
      var avg = el('div', 'avg');
      avg.appendChild(el('b', null, feed.average.toFixed(1)));
      var label = el('span');
      label.appendChild(document.createTextNode('average from'));
      label.appendChild(el('br'));
      label.appendChild(document.createTextNode(feed.rated + (feed.rated === 1 ? ' customer' : ' customers')));
      avg.appendChild(label);
      head.appendChild(avg);
    }
    root.appendChild(head);
    return head;
  }

  // Masonry without gaps: cards go into the shortest column, then each card
  // grows in proportion to its size so every column ends at the same line.
  function wall(feed, inner, width) {
    var st = feed.settings;
    var cols = Math.max(1, Math.min(st.maxColumns || 3, width >= 900 ? 3 : width >= 600 ? 2 : 1, feed.items.length));
    var grid = el('div', 'grid');
    grid.style.gridTemplateColumns = 'repeat(' + cols + ', minmax(0, 1fr))';
    var columns = [];
    var heights = [];
    for (var c = 0; c < cols; c++) {
      columns.push(el('div', 'col'));
      heights.push(0);
      grid.appendChild(columns[c]);
    }

    var highlights = st.highlights || [];
    var h = 0;
    feed.items.forEach(function (item) {
      var shortest = heights.indexOf(Math.min.apply(null, heights));
      var w = weight(item);
      var color = null;
      if (item.kind === 'text' && highlights.length && (item.featured || isShort(item))) {
        color = highlights[h++ % highlights.length];
      }
      var node = card(item, feed, { highlight: color });
      node.style.flex = Math.max(1, Math.round(w)) + ' 1 auto';
      columns[shortest].appendChild(node);
      heights[shortest] += w + 1;
    });
    inner.appendChild(grid);
  }

  function carousel(feed, inner, head) {
    var track = el('div', 'track');
    track.setAttribute('tabindex', '0');
    track.setAttribute('aria-label', 'Testimonials');
    feed.items.forEach(function (item) {
      track.appendChild(card(item, feed, {}));
    });
    var navs = el('div', 'navs');
    var prev = el('button', 'nav');
    var next = el('button', 'nav');
    prev.type = next.type = 'button';
    prev.setAttribute('aria-label', 'Previous');
    next.setAttribute('aria-label', 'Next');
    prev.appendChild(svg('M15 5l-7 7 7 7 1.4-1.4L10.8 12l5.6-5.6z', 18));
    next.appendChild(svg('M9 5l7 7-7 7-1.4-1.4 5.6-5.6-5.6-5.6z', 18));
    function step(dir) {
      var first = track.firstElementChild;
      var amount = first ? first.getBoundingClientRect().width + 18 : 300;
      track.scrollBy({ left: dir * amount, behavior: 'smooth' });
    }
    function update() {
      prev.disabled = track.scrollLeft <= 2;
      next.disabled = track.scrollLeft + track.clientWidth >= track.scrollWidth - 2;
    }
    prev.addEventListener('click', function () { step(-1); });
    next.addEventListener('click', function () { step(1); });
    track.addEventListener('scroll', update, { passive: true });
    navs.appendChild(prev);
    navs.appendChild(next);
    if (head) head.appendChild(navs);
    else inner.appendChild(navs);
    inner.appendChild(track);
    requestAnimationFrame(update);
  }

  function single(feed, inner, state) {
    var box = el('div', 'single');
    inner.appendChild(box);
    var i = 0;
    function show() {
      box.textContent = '';
      box.appendChild(card(feed.items[i], feed, {}));
    }
    show();
    var still = window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    var texts = feed.items.filter(function (it) { return it.kind === 'text'; });
    if (!still && texts.length > 1 && feed.items[0].kind === 'text') {
      feed.items = texts;
      state.timer = setInterval(function () {
        var fig = box.firstElementChild;
        if (fig) fig.style.opacity = '0';
        setTimeout(function () {
          i = (i + 1) % feed.items.length;
          show();
        }, 400);
      }, 8000);
    }
  }

  function render(host, feed, state) {
    var root = state.root;
    var width = host.getBoundingClientRect().width || 1000;
    if (state.timer) clearInterval(state.timer);
    root.textContent = '';
    root.appendChild(el('style', null, css(feed.settings)));
    var pp = el('div', 'pp' + (feed.kind === 'card' ? ' compact' : ''));
    var inner = el('div', 'inner');
    pp.appendChild(inner);
    root.appendChild(pp);

    var head = header(feed, inner);
    if (!feed.items.length) {
      inner.appendChild(el('p', 'empty', 'No testimonials to show yet.'));
      return;
    }
    if (feed.kind === 'carousel') carousel(feed, inner, head);
    else if (feed.kind === 'card') single(feed, inner, state);
    else wall(feed, inner, width);

    if (feed.kind === 'wall') {
      inner.appendChild(el('p', 'note', 'Every testimonial was sent in by the customer, who agreed to it being shown here.'));
    }
  }

  function mount(host, opts) {
    opts = opts || {};
    var state = host.__proofpost;
    if (!state) {
      state = { root: host.attachShadow ? host.attachShadow({ mode: 'open' }) : host };
      host.__proofpost = state;
    }
    function draw(feed) {
      state.feed = feed;
      if (opts.settings) feed.settings = Object.assign({}, feed.settings, opts.settings);
      if (opts.kind) feed.kind = opts.kind;
      render(host, feed, state);
      if (!state.observer && window.ResizeObserver) {
        var lastCols = null;
        state.observer = new ResizeObserver(function () {
          var w = host.getBoundingClientRect().width;
          var cols = w >= 900 ? 3 : w >= 600 ? 2 : 1;
          if (cols !== lastCols && state.feed && state.feed.kind === 'wall') {
            lastCols = cols;
            render(host, state.feed, state);
          }
        });
        state.observer.observe(host);
      }
    }
    if (opts.feed) {
      draw(JSON.parse(JSON.stringify(opts.feed)));
      return;
    }
    var base = opts.base || host.getAttribute('data-proofpost-base') || BASE;
    var token = opts.token || host.getAttribute('data-proofpost');
    fetch(base + '/api/public/widgets/' + encodeURIComponent(token))
      .then(function (r) {
        if (!r.ok) throw new Error('ProofPost widget ' + token + ' returned ' + r.status);
        return r.json();
      })
      .then(draw)
      .catch(function (err) {
        if (window.console) console.warn(err.message);
      });
  }

  function scan() {
    var nodes = document.querySelectorAll('[data-proofpost]');
    var lazy = 'IntersectionObserver' in window;
    var io = lazy && new IntersectionObserver(function (entries) {
      entries.forEach(function (e) {
        if (e.isIntersecting) {
          io.unobserve(e.target);
          mount(e.target);
        }
      });
    }, { rootMargin: '400px' });
    for (var i = 0; i < nodes.length; i++) {
      if (nodes[i].__proofpost) continue;
      if (lazy) io.observe(nodes[i]);
      else mount(nodes[i]);
    }
  }

  window.ProofPost = { version: 1, mount: mount, scan: scan };

  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', scan);
  else scan();
})();
