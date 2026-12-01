"""Create a new private password digest for the quiz service."""
import argparse
from getpass import getpass
from hashlib import pbkdf2_hmac
import os

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("output", help="new digest file")
args = parser.parse_args()
password = getpass("访问密码：")
if not password or password != getpass("再次输入："):
    parser.error("两次密码必须一致且非空")
salt = os.urandom(24)
digest = pbkdf2_hmac("sha256", password.encode("utf-8"), salt, 210_000)
with os.fdopen(os.open(args.output, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600), "w") as file:
    file.write(f"{salt.hex()}:{digest.hex()}\n")
