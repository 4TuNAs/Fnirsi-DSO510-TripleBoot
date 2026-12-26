import hashlib
import pathlib
import json
import sys

root = pathlib.Path(__file__).resolve().parent
errors = []
for item in json.loads((root / 'upstream.json').read_text()):
    path = root / 'upstream' / item['path']
    if not path.is_file():
        errors.append(f'missing: {item["path"]}')
        continue
    data = path.read_bytes()
    digest = hashlib.sha1(b'blob %d\0' % len(data) + data).hexdigest()
    if digest != item['sha'] or len(data) != item['size']:
        errors.append(f'upstream mismatch: {item["path"]}')
if errors:
    sys.exit('\n'.join(errors))
print('All pinned upstream files verified')
