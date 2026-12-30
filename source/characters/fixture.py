"""Small original geometry and pixels for local KJK loader tests, never for play."""
from struct import pack, pack_into


def triangle(name, texture=None, size=1.0):
    """Build a K1 MDL/MDX pair with one textured, counterclockwise triangle."""
    texture = texture or name + "01"
    if not 0 < len(name) <= 16 or not 0 < len(texture) <= 16:
        raise ValueError("Expected a 1–16 byte resource name")
    points = [(0., 0.), (1., 0.), (0., 1.)]
    mdx = b"".join(pack("<8f", x * size, y * size, 0., 0., 0., 1., x, y)
                   for x, y in points)
    root, child, mesh, face, links = 256, 336, 416, 748, 780
    data = bytearray(links + 4)
    pack_into("<I4x32s2I", data, 0, 4273776, name.encode("ascii"), root, 2)
    data[76] = 2
    data[83] = 1
    pack_into("<8f4s", data, 104, 0., 0., 0., size, size, 0., size, 1., b"null")
    pack_into("<5I", data, 176, len(mdx), 0, 196, 2, 2)
    pack_into("<2I20s12s", data, 196, 204, 224, name.encode("ascii"), b"triangle")
    for pos, flags, index, parent in ((root, 1, 0, 0), (child, 0x21, 1, root)):
        pack_into("<3H", data, pos, flags, index, index)
        pack_into("<I", data, pos + 12, parent)
        pack_into("<f", data, pos + 28, 1.)
    pack_into("<3I", data, root + 44, links, 1, 1)
    pack_into("<I", data, links, child)
    pack_into("<3I6f", data, mesh + 8, face, 1, 1, 0., 0., 0., size, size, 0.)
    pack_into("<6f4x32s", data, mesh + 60, *([1.] * 6), texture.encode("ascii"))
    pack_into("<13i", data, mesh + 252, 32, 0x23, 0, 12, -1, 24, *([-1] * 7))
    pack_into("<HH6B", data, mesh + 304, 3, 1, 0, 0, 0, 1, 0, 1)
    pack_into("<4fI3h3H", data, face, 0., 0., 1., 0., 0, -1, -1, -1, 0, 1, 2)
    return pack("<3I", 0, len(data), len(mdx)) + data, mdx


def tpc(red=200):
    return pack("<IfHHBB114x", 0, 1., 2, 2, 4, 1) + bytes([red, 120, 45, 255]) * 4


def tga(red=100):
    return pack("<2xB9xHHBB", 2, 2, 2, 24, 0) + bytes([45, 120, red]) * 4


def resources():
    files = {"n_traskh.tga": tga(), "n_traskh.txi": b"mipmap 1\n"}
    for i, name in enumerate(("n_repsold", "n_repsold_f")):
        files[name + ".mdl"], files[name + ".mdx"] = triangle(name, size=i + 1.)
        files[name + "01.tpc"] = tpc(200 + i)
    return files


def make_sources(root):
    """Produce mixed ZIP/directory inputs, each with a deliberately tiny test mesh."""
    import zipfile
    root.mkdir()

    def pair(stem, texture=None, size=1.):
        return dict(zip((stem + ".mdl", stem + ".mdx"), triangle(stem, texture, size)))

    paths = {}
    paths["jc"] = root / "uniform.zip"
    with zipfile.ZipFile(paths["jc"], "x", compression=zipfile.ZIP_DEFLATED) as z:
        for name, blob in resources().items():
            z.writestr("JC/Override/" + name.upper(), blob)
        z.writestr("JC/Optional Player Clothing/n_repsold.mdl", b"not selected")
        z.writestr("JC/Override/appearance.2da", b"not selected")

    cards = {
        "redrob": {
            **pair("pmha01", "pmha01"), "pmha01.tga": tga(), "pmha01d1.tga": tga(22),
            **pair("pmbbm"), "pmbbm01.tpc": tpc(), **pair("n_repsold_f", size=5.),
            "n_repsold_f01.tga": tga(45), "n_traskh.tga": tga(21),
            "n_traskh.txi": b"mipmap 1\n", **pair("p_carthh", size=6.),
            "p_carthh01.tpc": tpc(), "p_carthh01.txi": b"mipmap 0\n",
            "other.uti": b"skip", "dialog.tlk": b"skip", "pmha01.ncs": b"skip",
        },
        "trask": {**pair("n_traskh", "n_traskh"), "patch.ini": b"skip", **pair("p_carthh")},
        "carth": {**pair("p_carthh", size=3.), "p_carthh01.tga": tga(232)},
        "party": {**pair("p_carthh", size=2.), "p_carthh01.tpc": tpc(),
                  **pair("p_bastilah", "p_bastilah04"), "p_bastilah04.tga": tga(18),
                  **pair("p_bastilabb"), **pair("p_carthbb"), "p_carthbb01.tpc": tpc(70)},
        "dorak": {**pair("n_dorakh", "n_dorakh"), "n_dorakh.tga": tga(73)},
    }
    for source, files in cards.items():
        paths[source] = root / source
        target = paths[source] / ("tslpatchdata" if source == "trask" else "Override")
        target.mkdir(parents=True)
        for name, data in files.items():
            (target / name).write_bytes(data)
    return paths
