#!/usr/bin/env python3
"""Inspect SABRE v3 USB/HID descriptors through sysfs without opening devices."""

import argparse
import json
from pathlib import Path


def read(path, binary=False):
    try:
        return path.read_bytes().hex(" ") if binary else path.read_text().strip()
    except OSError as error:
        return {"error": str(error)}


def collect(sysfs, product_ids):
    devices = []
    for usb in sorted((sysfs / "bus/usb/devices").glob("*")):
        if not (usb / "idVendor").exists():
            continue
        if read(usb / "idVendor") != "1b1c" or read(usb / "idProduct") not in product_ids:
            continue
        interfaces = []
        for interface in sorted(usb.glob(usb.name + ":*")):
            interfaces.append({
                "number": read(interface / "bInterfaceNumber"),
                "class": read(interface / "bInterfaceClass"),
                "subclass": read(interface / "bInterfaceSubClass"),
                "protocol": read(interface / "bInterfaceProtocol"),
                "endpoints": [{
                    "address": read(endpoint / "bEndpointAddress"),
                    "attributes": read(endpoint / "bmAttributes"),
                    "max_packet_size": read(endpoint / "wMaxPacketSize"),
                    "interval": read(endpoint / "bInterval"),
                } for endpoint in sorted(interface.glob("ep_*"))],
            })
        hid = []
        for node in sorted((sysfs / "class/hidraw").glob("*")):
            # Match the physical USB parent, rather than another device with the same PID.
            if usb.resolve() not in (node / "device").resolve().parents:
                continue
            hid.append({
                "node": "/dev/" + node.name,
                "interface": (node / "device").resolve().parent.name,
                "report_descriptor": read(node / "device/report_descriptor", binary=True),
            })
        devices.append({
            "usb_path": usb.name,
            "vendor_id": read(usb / "idVendor"),
            "product_id": read(usb / "idProduct"),
            "product": read(usb / "product"),
            "bcd_device": read(usb / "bcdDevice"),
            "usb_descriptors": read(usb / "descriptors", binary=True),
            "interfaces": interfaces,
            "hid": hid,
        })
    return devices


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--sysfs", type=Path, default=Path("/sys"))
    parser.add_argument("--pid", action="append", help="Product ID in hex; repeat to select multiple IDs")
    args = parser.parse_args()
    try:
        product_ids = {f"{int(pid, 16):04x}" for pid in (args.pid or ["2b42", "2b3f"])}
    except ValueError:
        parser.error("--pid must be a hexadecimal USB product ID")
    devices = collect(args.sysfs, product_ids)
    print(json.dumps({"devices": devices}, indent=2))
    return 0 if devices else 1


if __name__ == "__main__":
    raise SystemExit(main())
