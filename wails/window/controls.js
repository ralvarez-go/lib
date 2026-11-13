(async () => {
  if (document.getElementById('fv-controls')) return;
  const { Window } = await import('/wails/runtime.js');
  const style = document.createElement('style');
  style.textContent = CSS_TEXT;
  document.head.append(style);
  const strip = document.createElement('div');
  strip.id = 'fv-drag';
  strip.addEventListener('dblclick', () => Window.ToggleMaximise());
  const box = document.createElement('div');
  box.id = 'fv-controls';
  box.innerHTML = '<button data-a="min" aria-label="Minimise">&#8211;</button>' +
    '<button data-a="max" aria-label="Maximise">&#9633;</button>' +
    '<button data-a="close" class="fv-close" aria-label="Close">&#10005;</button>';
  box.addEventListener('click', (e) => {
    const a = e.target.closest('button')?.dataset.a;
    if (a === 'min') Window.Minimise();
    if (a === 'max') Window.ToggleMaximise();
    if (a === 'close') Window.Close();
  });
  document.body.append(strip, box);
})();
