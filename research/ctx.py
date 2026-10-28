import mmap, re, sys
path = sys.argv[1]
needles = sys.argv[2:]
with open(path, 'rb') as f:
    m = mmap.mmap(f.fileno(), 0, access=mmap.ACCESS_READ)
    for n in needles:
        b = n.encode()
        print("=" * 20, n)
        pos = 0; shown = 0; seen = set()
        while shown < 2:
            i = m.find(b, pos)
            if i < 0: break
            pos = i + len(b)
            seg = m[max(0, i-700): i+900].decode('latin-1')
            seg = re.sub(r'[^\x20-\x7e\n]', '', seg)
            key = seg[600:700]
            if key in seen: continue
            seen.add(key); shown += 1
            print(f"--- offset {i}"); print(seg)
