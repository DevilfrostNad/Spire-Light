"""Generate and validate the two experimental hair masks for the K1 stock Trask UVs."""
import argparse
import hashlib
from pathlib import Path


PINS = {
    "first": "41364c7790686070f076dd25f9ce457e8ff2a905de45bb2d019fd6ea4fe88ea3",
    "soft": "e28fb9d6fee4eb1a1ebad06e004db45a6e365d7d05a2af36a6ece293131fe46a",
}


def edge(x):
    x = max(0.0, min(1.0, x))
    return x*x*(3-2*x)


def blue(x, y, variant):
    # Keep the hair weight away from the adjacent eye, ear and teeth islands.
    if variant == "first":
        limit = min(246, max(193, 193+(105-x)*1.3, 193+(x-183)*0.45))
        top = edge((y-limit)/8)*edge((237-x)/8)
        side = edge((x-222)/15)*edge((y-58)/14)*edge((200-y)/16)
        return int(0.5 + max(122*top, 91*side))
    limit = min(242, max(189, 189+(107-x)*1.48, 189+(x-183)*0.335))
    top = edge((y-limit)/9)*edge((240-x)/12)
    side = edge((x-222)/17)*edge((y-56)/12)*edge((205-y)/10)
    return int(0.5 + 80*max(top, side))


def mask(variant):
    # Bottom-up BGR. Red keeps the skin response, blue adds the hair lobe.
    n = 128
    data = bytearray(18)
    data[2], data[12], data[14], data[16] = 2, n, n, 24
    for y in range(1, 2*n, 2):
        for x in range(1, 2*n, 2):
            weight = blue(x, y, variant)
            data.extend((weight, 0, 255-weight))
    if hashlib.sha256(data).hexdigest() != PINS[variant]:
        raise ValueError("The mask differs from the tested variant")
    return bytes(data)


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("variant", choices=PINS)
    cli.add_argument("--out", type=Path, help="New empty test directory outside the game and repository")
    args = cli.parse_args()
    buf = mask(args.variant)
    if args.out:
        args.out.mkdir()
        with (args.out / "n_traskh_slp.tga").open("xb") as f:
            f.write(buf)
    print(PINS[args.variant])
