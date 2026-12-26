// Routes the web app's API calls through the Wails JavaScript bridge. See
// wails.Fetcher for why a Wails Android web view needs it. Injected into
// index.html by wailskit.FetchShim, which swaps the routes placeholder for a JSON array.
(() => {
  'use strict';
  const bridge = window.wails;
  if (window.__wailskitFetch || !bridge || typeof bridge.invokeAsync !== 'function') {
    return;
  }
  window.__wailskitFetch = true;

  const ROUTES = __ROUTES__;
  const METHOD = 'go.ralva.dev/lib/wails.Fetcher.Fetch';
  const NULL_BODY = [101, 103, 204, 205, 304];
  const pending = new Map();
  let seq = 0;

  // The Wails runtime assigns the same global when it loads. Keep its callback
  // and forward anything that is not ours, so both transports keep working.
  let previous = typeof window._wailsAndroidCallback === 'function' ? window._wailsAndroidCallback : null;
  const dispatch = (id, data, err) => {
    const call = pending.get(id);
    if (!call) {
      if (previous) previous(id, data, err);
      return;
    }
    pending.delete(id);
    if (err) {
      call.reject(new TypeError(err));
      return;
    }
    let envelope;
    try {
      envelope = JSON.parse(data == null ? '{}' : data);
    } catch (e) {
      call.reject(new TypeError('unreadable bridge response'));
      return;
    }
    if (!envelope.ok) {
      call.reject(new TypeError(envelope.error || 'bridge call failed'));
      return;
    }
    call.resolve(envelope.data);
  };
  Object.defineProperty(window, '_wailsAndroidCallback', {
    configurable: true,
    get: () => dispatch,
    set: (fn) => {
      previous = typeof fn === 'function' ? fn : null;
    },
  });

  const toBase64 = (buffer) => {
    const bytes = new Uint8Array(buffer);
    let text = '';
    for (let i = 0; i < bytes.length; i += 0x8000) {
      text += String.fromCharCode.apply(null, bytes.subarray(i, i + 0x8000));
    }
    return btoa(text);
  };
  const fromBase64 = (text) => {
    const binary = atob(text);
    const bytes = new Uint8Array(binary.length);
    for (let i = 0; i < binary.length; i++) bytes[i] = binary.charCodeAt(i);
    return bytes;
  };
  const matches = (url) =>
    url.origin === location.origin &&
    ROUTES.some((route) => (route.prefix ? url.pathname.startsWith(route.path) : url.pathname === route.path));

  const call = (payload) =>
    new Promise((resolve, reject) => {
      const id = 'wk-' + ++seq + '-' + Date.now();
      pending.set(id, { resolve, reject });
      const clientId = (window._wails && window._wails.clientId) || '';
      bridge.invokeAsync(
        id,
        JSON.stringify({
          object: 0,
          method: 0,
          windowName: '',
          clientId,
          args: { 'call-id': id, methodName: METHOD, args: [payload] },
        }),
      );
    });

  const nativeFetch = window.fetch.bind(window);
  window.fetch = async (input, init) => {
    let url;
    try {
      url = new URL(typeof input === 'string' || input instanceof URL ? String(input) : input.url, location.href);
    } catch (e) {
      return nativeFetch(input, init);
    }
    if (!matches(url)) return nativeFetch(input, init);

    const request = new Request(typeof input === 'string' || input instanceof URL ? url.href : input, init);
    if (request.signal.aborted) throw new DOMException('The operation was aborted.', 'AbortError');
    const hasBody = request.method !== 'GET' && request.method !== 'HEAD';
    const headers = {};
    request.headers.forEach((value, name) => {
      headers[name] = [value];
    });
    const result = await call({
      method: request.method,
      path: url.pathname + url.search,
      headers,
      body: hasBody ? toBase64(await request.arrayBuffer()) : '',
    });
    const out = new Headers();
    Object.entries(result.headers || {}).forEach(([name, values]) => {
      (values || []).forEach((value) => out.append(name, value));
    });
    const body = NULL_BODY.includes(result.status) || !result.body ? null : fromBase64(result.body);
    return new Response(body, { status: result.status, headers: out });
  };
})();
