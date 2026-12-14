#!/usr/bin/env python3
"""Combine single-architecture Mach-O executables into one universal binary.

Usage: makefat.py OUTPUT INPUT [INPUT ...]

Replacement for Apple's `lipo -create` on non-macOS build hosts.  The output
uses the classic 32-bit fat header (FAT_MAGIC), which is what lipo produces for
binaries of this size and is understood by every macOS version we support.
"""

import os
import struct
import sys

FAT_MAGIC = 0xCAFEBABE
MH_MAGIC = 0xFEEDFACE
MH_MAGIC_64 = 0xFEEDFACF

# cputype -> cpusubtype used by lipo/ld for the slices we build.
CPU_SUBTYPES = {
    0x01000007: 3,  # CPU_TYPE_X86_64 / CPU_SUBTYPE_X86_64_ALL
    0x0100000C: 0,  # CPU_TYPE_ARM64 / CPU_SUBTYPE_ARM64_ALL
}

ALIGN_EXP = 14  # 16 KiB, the alignment lipo uses for x86_64 and arm64 slices


def align_up(value, alignment):
    return (value + alignment - 1) & ~(alignment - 1)


def read_cputype(path):
    with open(path, "rb") as f:
        header = f.read(8)
    if len(header) < 8:
        raise SystemExit(f"{path}: not a Mach-O file (too short)")
    magic = struct.unpack("<I", header[:4])[0]
    if magic not in (MH_MAGIC, MH_MAGIC_64):
        raise SystemExit(f"{path}: not a Mach-O file (magic 0x{magic:08x})")
    cputype = struct.unpack("<I", header[4:8])[0]
    if cputype not in CPU_SUBTYPES:
        raise SystemExit(f"{path}: unsupported cputype 0x{cputype:08x}")
    return cputype


def main(argv):
    if len(argv) < 3:
        raise SystemExit(__doc__)
    output, inputs = argv[1], argv[2:]

    slices = []
    for path in inputs:
        with open(path, "rb") as f:
            data = f.read()
        slices.append((read_cputype(path), data))

    slices.sort(key=lambda item: item[0])
    if len({cputype for cputype, _ in slices}) != len(slices):
        raise SystemExit("duplicate architecture in input files")

    count = len(slices)
    offset = 8 + 20 * count
    header = struct.pack(">II", FAT_MAGIC, count)
    payloads = []
    for cputype, data in slices:
        offset = align_up(offset, 1 << ALIGN_EXP)
        header += struct.pack(
            ">IIIII",
            cputype,
            CPU_SUBTYPES[cputype],
            offset,
            len(data),
            ALIGN_EXP,
        )
        payloads.append((offset, data))
        offset += len(data)

    with open(output, "wb") as f:
        f.write(header)
        for slice_offset, data in payloads:
            f.seek(slice_offset)
            f.write(data)
    os.chmod(output, 0o755)


if __name__ == "__main__":
    main(sys.argv)
