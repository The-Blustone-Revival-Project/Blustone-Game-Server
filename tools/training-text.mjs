// SPDX-License-Identifier: GPL-3.0-only
import { readFileSync } from 'node:fs';

// Training displays a static string next to a separate, level-dependent preview.
// Never send the detail popup's formula tokens or evaluate them at a fixed level.
function summary(text) {
  return text.split(/\\n|\r?\n/)[0]
    .replace(/Deals (?:a total of )?\[value\] /g, 'Deals ')
    .replace(/ by (?:a total of )?\[value\]%?(?: of the maximum HP)?/g, '')
    .replace(/\[value\]% of the maximum HP/g, 'HP')
    .replace(/ for \[duration\] second\(s\)/g, ' briefly')
    .replace(/\bthe ([A-Za-z ]{1,24}) of self\b/g, "the hunter's $1")
    .replace('when the battle starts', 'at battle start')
    .replace('on self', 'to the hunter')
    .trim();
}

export function trainingText(root) {
  const load = table => JSON.parse(readFileSync(new URL('resources/reference/episodes/'+table+'.json', root)));
  const rows = load('SKILL_REF'), tags = load('SKILL_TAG'), titles = load('TAG_REF');
  return (id, skill) => {
    if (!skill.effect.length) return skill; // Non-combat materials.
    const key = id+'|'+skill.type;
    // Original English Skill Training screenshot supplied by the project owner.
    if (key === '025|1') return {...skill, name:'RIP-Teddy',
      desc:'The enemy is blown apart as they are caught off-guard by the appearance of a teddy bear.'};

    // Active and critical skills lead with a cost or activation chance.
    // Keep the exact awakened/variant ID, and prefer the primary effect.
    const first = rows[key+'|0']?.EN;
    const start = /^(Uses |This effect has )/.test(first) ? 1 : 0;
    let desc = skill.desc;
    if (!desc) {
      desc = '';
      for (let i=start; rows[key+'|'+i]; i++) {
        const line = summary(rows[key+'|'+i].EN);
        if (!line || desc.includes(line)) continue;
        if (desc && desc.length+1+line.length > 110) break;
        desc = desc ? desc+' '+line : line;
      }
    }
    let name = skill.name;
    if (/^Skill [1-5]$/.test(name)) {
      const tag = tags[key]?.TAG_KEY.split(',')[0];
      name = titles[tag+'|TITLE']?.EN ?? name;
    }
    if (!desc || /\[|\]|\\n/.test(desc) || desc.length > 110) throw Error('Invalid training text for '+key);
    return {...skill,name,desc};
  };
}
