// palettes.js: writes the presets' colours into ui/themes.css, between its two marks. The colours
// themselves come from ui/style.js, where the hues of each preset are. Run: node tools/palettes.js
const fs = require('fs'), path = require('path'), S = require('../ui/style.js'), file = path.join(__dirname, '../ui/themes.css'), out = [];
for (const kind in S.PRESETS) for (const [id, , a, b, k] of S.PRESETS[kind]) for (const dark of [true, false]) out.push(S.css(`${kind}-${id}`, kind, a, b, k, dark));
const css = fs.readFileSync(file, 'utf8').replace(/(\/\* palettes: written by tools\/palettes\.js \*\/\n)[\s\S]*?(\/\* palettes end \*\/)/, (_, a, b) => a + out.join('\n') + '\n' + b); fs.writeFileSync(file, css); console.log(out.length + ' sets written');
