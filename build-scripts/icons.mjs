import { readFileSync,writeFileSync,copyFileSync } from 'node:fs';
const icons = ('globe cloud cloud-off activity arrow-down-to-line arrow-up-from-line audio-lines audio-waveform wifi monitor speaker volume-2 headphones laptop smartphone monitor-speaker settings-2 settings circle-help circle-question-mark refresh-cw chevron-down chevron-right chevron-left arrow-up-right check check-check circle-check circle-check-big circle-alert triangle-alert copy link link-2 mic mic-2 mic-off radio lock lock-keyhole shield-check shield-alert scan-line qr-code x x-circle circle-x clock-3 timer network cable unplug plug zap download arrow-right pause play square power power-off radio-tower cast sliders-horizontal menu book-open rotate-cw clipboard clipboard-paste ellipsis dot audio-waveform bluetooth lock-open trash-2 switch-camera external-link wand-sparkles laptop-minimal wifi-off info badge-check arrow-left gauge list-filter').split(' ');
const root='.build/qa/node_modules/lucide-static/';
let obj={};
for (const key of new Set(icons)){
  try {
    let input=readFileSync(root+'icons/'+key+'.svg','utf8');
    obj[key]=input.split(/<svg[^>]*>/s)[1].split('</svg>')[0].replaceAll(/\s+/g,' ').trim();
  }catch{ throw new Error('Missing Lucide icon: '+key) }
}
writeFileSync('src/web/icons.js','// Lucide • ISC, see docs/licenses/Lucide.txt\nwindow.AirIcons = '+JSON.stringify(obj,null,1)+';\n');
copyFileSync(root+'LICENSE','docs/licenses/Lucide.txt');
