#!/usr/bin/env python3
"""Render original SVG icon; requires isolated Pillow+CairoSVG, no image API."""
from pathlib import Path
import json,io
import cairosvg
from PIL import Image
root=Path(__file__).resolve().parents[1]
source=root/'artwork/our-place-icon.svg';dest=root/'OurPlace/Assets.xcassets/AppIcon.appiconset'
master=Image.open(io.BytesIO(cairosvg.svg2png(url=str(source)))).convert('RGB')
assert master.size==(1024,1024)
images=[]
for idiom,sizes in [('iphone',[(20,2),(20,3),(29,2),(29,3),(40,2),(40,3),(60,2),(60,3)]),('ipad',[(20,1),(20,2),(29,1),(29,2),(40,1),(40,2),(76,1),(76,2),(83.5,2)]),('ios-marketing',[(1024,1)])]:
 for size,scale in sizes:
  px=int(size*scale);name=f'icon-{px}.png'
  master.resize((px,px),Image.Resampling.LANCZOS).save(dest/name)
  images.append({'idiom':idiom,'size':f'{size}x{size}','scale':f'{scale}x','filename':name})
(dest/'Contents.json').write_text(json.dumps({'images':images,'info':{'author':'xcode','version':1}},indent=2)+'\n')
(dest.parent/'Contents.json').write_text('{"info":{"author":"xcode","version":1}}\n')
for image in images:
 f=Image.open(dest/image['filename']);assert f.mode=='RGB' and 'transparency' not in f.info
print('PASS: original 1024 icon and all 18 opaque app icon slots')
