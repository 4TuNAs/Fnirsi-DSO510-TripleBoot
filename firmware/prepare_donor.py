"""Prepare the exact V1.0.3 + APRE dual-boot donor from locally obtained files."""
import hashlib
import pathlib
import sys
import struct

STOCK_SHA = 'ae8b83a5428da4aa660ef7033111316c4bdbd8d8bae218538e29b20d8aff4351'
APRE_SHA = '68d5d40ced7eff334d4b0c018e20994495ab364caedbbc7ec170f0a9a91c11ef'
DONOR_SHA = '54e04ba2d4d40dffb0ef2d820971d1c7719b7dfbd89f90be1e61b3897e2b1fee'

def sha(data):
    return hashlib.sha256(data).hexdigest()

def prepare(stock, apre):
    if len(stock) != 271808 or sha(stock) != STOCK_SHA:
        raise ValueError('Stock file is not the exact supported FNIRSI V1.0.3 image')
    if len(apre) != 670632 or sha(apre) != APRE_SHA:
        raise ValueError('APRE file is not the exact supported V2.0.5 + APRE v0.49 image')
    donor = bytearray(b'\xff' * len(apre))
    donor[:len(stock)] = stock
    donor[0x7f000:] = apre[0x7f000:]
    struct.pack_into('<I', donor, 0x33c, 0x0809e14d)
    if sha(donor) != DONOR_SHA:
        raise ValueError('Generated donor hash mismatch')
    return donor

if __name__ == '__main__':
    if len(sys.argv) != 4:
        sys.exit('Usage: python prepare_donor.py stock.bin apre-dual.bin output.bin')
    src, ap, dst = map(pathlib.Path, sys.argv[1:])
    if dst.resolve() in (src.resolve(), ap.resolve()):
        sys.exit('Output cannot overwrite input')
    result = prepare(src.read_bytes(), ap.read_bytes())
    with dst.open('xb') as f:
        f.write(result)
    print(f'{dst}: {len(result)} bytes, SHA-256 {sha(result)}')
