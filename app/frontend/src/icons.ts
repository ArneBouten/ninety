// Phosphor icons (MIT): duotone for the toolbar tiles, regular elsewhere.

import i0 from '@phosphor-icons/core/assets/duotone/file-plus-duotone.svg?raw'
import i1 from '@phosphor-icons/core/assets/duotone/folder-open-duotone.svg?raw'
import i2 from '@phosphor-icons/core/assets/duotone/floppy-disk-duotone.svg?raw'
import i3 from '@phosphor-icons/core/assets/duotone/play-duotone.svg?raw'
import i4 from '@phosphor-icons/core/assets/duotone/stop-duotone.svg?raw'
import i5 from '@phosphor-icons/core/assets/duotone/chart-line-duotone.svg?raw'
import i6 from '@phosphor-icons/core/assets/duotone/graph-duotone.svg?raw'
import i7 from '@phosphor-icons/core/assets/duotone/export-duotone.svg?raw'
import i8 from '@phosphor-icons/core/assets/duotone/printer-duotone.svg?raw'
import i9 from '@phosphor-icons/core/assets/regular/question.svg?raw'
import i10 from '@phosphor-icons/core/assets/regular/magnifying-glass.svg?raw'
import i11 from '@phosphor-icons/core/assets/regular/x.svg?raw'
import i12 from '@phosphor-icons/core/assets/regular/folder.svg?raw'
import i13 from '@phosphor-icons/core/assets/regular/folder-simple.svg?raw'
import i14 from '@phosphor-icons/core/assets/regular/file-text.svg?raw'
import i15 from '@phosphor-icons/core/assets/regular/table.svg?raw'
import i16 from '@phosphor-icons/core/assets/regular/gear-six.svg?raw'
import i17 from '@phosphor-icons/core/assets/regular/database.svg?raw'
import i18 from '@phosphor-icons/core/assets/regular/warning.svg?raw'
import i19 from '@phosphor-icons/core/assets/regular/warning-circle.svg?raw'
import i20 from '@phosphor-icons/core/assets/regular/check-circle.svg?raw'
import i21 from '@phosphor-icons/core/assets/regular/arrow-square-out.svg?raw'
import i22 from '@phosphor-icons/core/assets/regular/caret-down.svg?raw'
import i23 from '@phosphor-icons/core/assets/regular/caret-right.svg?raw'
import i24 from '@phosphor-icons/core/assets/regular/file.svg?raw'
import i25 from '@phosphor-icons/core/assets/regular/files.svg?raw'
import i26 from '@phosphor-icons/core/assets/regular/circle-notch.svg?raw'
import i27 from '@phosphor-icons/core/assets/regular/info.svg?raw'
import i28 from '@phosphor-icons/core/assets/regular/clock-counter-clockwise.svg?raw'
import i29 from '@phosphor-icons/core/assets/regular/play.svg?raw'
import i30 from '@phosphor-icons/core/assets/regular/stop.svg?raw'
import i31 from '@phosphor-icons/core/assets/regular/arrow-right.svg?raw'
import i32 from '@phosphor-icons/core/assets/regular/text-aa.svg?raw'
import i33 from '@phosphor-icons/core/assets/regular/list-magnifying-glass.svg?raw'
import i34 from '@phosphor-icons/core/assets/regular/tree-structure.svg?raw'
import i35 from '@phosphor-icons/core/assets/regular/file-plus.svg?raw'
import i36 from '@phosphor-icons/core/assets/regular/folder-open.svg?raw'
import i37 from '@phosphor-icons/core/assets/duotone/folder-simple-duotone.svg?raw'
import i38 from '@phosphor-icons/core/assets/duotone/table-duotone.svg?raw'
import i39 from '@phosphor-icons/core/assets/duotone/question-duotone.svg?raw'
import i41 from '@phosphor-icons/core/assets/regular/arrows-in-simple.svg?raw'
import i42 from '@phosphor-icons/core/assets/regular/arrows-out-simple.svg?raw'
import i43 from '@phosphor-icons/core/assets/regular/caret-left.svg?raw'
import i40 from '@phosphor-icons/core/assets/duotone/swap-duotone.svg?raw'

const icons: Record<string, string> = {
  'duotone:file-plus': i0,
  'duotone:folder-open': i1,
  'duotone:floppy-disk': i2,
  'duotone:play': i3,
  'duotone:stop': i4,
  'duotone:chart-line': i5,
  'duotone:graph': i6,
  'duotone:export': i7,
  'duotone:printer': i8,
  'regular:question': i9,
  'regular:magnifying-glass': i10,
  'regular:x': i11,
  'regular:folder': i12,
  'regular:folder-simple': i13,
  'regular:file-text': i14,
  'regular:table': i15,
  'regular:gear-six': i16,
  'regular:database': i17,
  'regular:warning': i18,
  'regular:warning-circle': i19,
  'regular:check-circle': i20,
  'regular:arrow-square-out': i21,
  'regular:caret-down': i22,
  'regular:caret-right': i23,
  'regular:file': i24,
  'regular:files': i25,
  'regular:circle-notch': i26,
  'regular:info': i27,
  'regular:clock-counter-clockwise': i28,
  'regular:play': i29,
  'regular:stop': i30,
  'regular:arrow-right': i31,
  'regular:text-aa': i32,
  'regular:list-magnifying-glass': i33,
  'regular:tree-structure': i34,
  'regular:file-plus': i35,
  'regular:folder-open': i36,
  'duotone:folder-simple': i37,
  'duotone:table': i38,
  'duotone:question': i39,
  'duotone:swap': i40,
  'regular:arrows-in-simple': i41,
  'regular:arrows-out-simple': i42,
  'regular:caret-left': i43,
}

export function icon(name: string, style: 'regular' | 'duotone' = 'regular', cls = 'i'): string {
  const svg = icons[`${style}:${name}`] ?? icons[`regular:${name}`] ?? ''
  return svg.replace('<svg ', `<svg class="${cls}" aria-hidden="true" focusable="false" `)
}
