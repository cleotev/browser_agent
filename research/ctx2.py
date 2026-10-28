import mmap, re, sys
path = sys.argv[1]
pats = sys.argv[2:]
with open(path, 'rb') as f:
    m = mmap.mmap(f.fileno(), 0, access=mmap.ACCESS_READ)
    for p in pats:
        print("=" * 20, p)
        shown = 0
        for mt in re.finditer(p.encode(), m):
            i = mt.start()
            seg = m[max(0, i-350): i+650].decode('latin-1')
            seg = re.sub(r'[^\x20-\x7e]', '', seg)
            if len(seg) < 200: continue
            print(f"--- offset {i}"); print(seg); shown += 1
            if shown >= 1: break
        if not shown: print("(no readable match)")
