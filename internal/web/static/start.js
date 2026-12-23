const go = new Go();
WebAssembly.instantiateStreaming(fetch("/static/app.wasm"), go.importObject)
  .then(({instance}) => go.run(instance));
