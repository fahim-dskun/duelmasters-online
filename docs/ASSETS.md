# Card data, artwork and third-party rights

The supplied project had two byte-identical `DuelMastersCards.json` files. The cleaned candidate retains one original local copy under `sim/api/carddata/`. Go embeds it during compilation. No external catalog download is needed; this is not proof that its redistribution is authorized.

The code originally obtained JPG scans from `https://scans.shobu.io`. That remains the default. External card scans and Google Fonts still require network access. The included logo files and supplied card text/catalog also need rights review. The software's MIT license and Sindre Slungaard attribution remain intact; they are not a license to redistribute third-party artwork, trademarks or printed rules text. The upstream code credits Shobu.io and the current UI credits Dskun. No new copyrighted scans have been downloaded or bundled.

## Optional authorized local images

If you obtain an authorized collection of JPGs (including `backside.jpg`), put them in `web/public/card-images/` using the exact card UID as the filename, e.g. `dm01-1.jpg` only if that is an actual UID. Verify the IDs with `/api/cards`. Enable `VITE_CARD_IMAGE_BASE=/card-images` in `web/.env.local` for a local build. This uses local files for all card images and does not fall back to the remote host, so a complete collection is needed. Rebuild. If you are authorized to redistribute them, deliberately add the files to the repository (the folder is ignored by default) and configure the same non-secret Vite variable in Render's build environment; the Dockerfile has a matching build argument. Do not add unlicensed files to GitHub. The test fixture uses generated placeholder art, not the official scans.

Before publishing even a free public fan game, check the [Wizards fan content policy](https://company.wizards.com/en/legal/fancontentpolicy) and obtain any necessary permissions from applicable rights holders and asset providers. Its restrictions include certain uses of logos, marks and game mechanics. Attribution alone does not resolve rights. Do not assume the original third-party catalog or scan service grants permission for your distribution. If you cannot obtain permission, keep the project local while replacing restricted assets/content with properly licensed alternatives. Do not use a private repository as a substitute for permission to operate a public site.

The V2.01 favicon is a resized 64×64 PNG derived from the supplied `images/tab_bar.png` asset. No external logo download was used. Review it for trademark and artwork permissions before publishing.
