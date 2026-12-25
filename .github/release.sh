#!/bin/bash
# 把 dist 里的东西放到这个版本的发布页上，再把整页的 SHA-256 重算一遍。
# Windows 和 Linux 的一编好就放；Mac 的机器常常要排队，晚到的自己补上来
set -e
t=$GITHUB_REF_NAME title="C 盘账本 / C Drive Ledger $GITHUB_REF_NAME"
if gh release view "$t" > /dev/null 2>&1; then # 在网页上先建好了发布页，就补进去
	gh release upload "$t" dist/* --clobber
else
	gh release create "$t" dist/* --title "$title" --notes-file .github/release.md --prerelease
fi
mkdir all && gh release download "$t" -D all && cd all && rm -f SHA256SUMS.txt
sha256sum * > ../SHA256SUMS.txt; cd ..; cat SHA256SUMS.txt
{ cat .github/release.md; printf '\n```\n'; cat SHA256SUMS.txt; echo '```'; } > notes.md
gh release upload "$t" SHA256SUMS.txt --clobber
gh release edit "$t" --title "$title" --notes-file notes.md --prerelease
