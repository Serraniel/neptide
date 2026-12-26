# Changelog

## [0.3.0](https://github.com/Serraniel/neptide/compare/v0.2.0...v0.3.0) (2026-12-26)


### Features

* **mcp:** let AI agents check for and run updates over MCP ([#82](https://github.com/Serraniel/neptide/issues/82)) ([8ea5900](https://github.com/Serraniel/neptide/commit/8ea5900e9458435f5011834cec3e514b5d5eabac))
* readable status of every target, with the last result and why ([#83](https://github.com/Serraniel/neptide/issues/83)) ([8be0781](https://github.com/Serraniel/neptide/commit/8be0781996fb6a9ff2681b1d470393c63612a2f6))


### Bug Fixes

* **deps:** Go 1.27.5 and x/net 0.64.0 for GO-2026-7052 ([#74](https://github.com/Serraniel/neptide/issues/74)) ([8abba44](https://github.com/Serraniel/neptide/commit/8abba44e02cb0f6264be1a2e3596779476ddc2df))
* **deps:** gorilla/websocket with a random mask key (GO-2026-6278) ([#68](https://github.com/Serraniel/neptide/issues/68)) ([71467c6](https://github.com/Serraniel/neptide/commit/71467c64e956c2f78056acdf2a3a19c217722768))
* **kuma:** call the match tag nepfleet-id ([#76](https://github.com/Serraniel/neptide/issues/76)) ([b5096ae](https://github.com/Serraniel/neptide/commit/b5096aefc49b0677c68aec78ad23984b4db785f3))
* **kuma:** match monitors by a nepfleet tag ([#75](https://github.com/Serraniel/neptide/issues/75)) ([9838f5e](https://github.com/Serraniel/neptide/commit/9838f5eabd7752b63469bb604fa9b26d69992b7f))
* **version:** a release inside a floating tag isn't newer than it ([#85](https://github.com/Serraniel/neptide/issues/85)) ([0cc809c](https://github.com/Serraniel/neptide/commit/0cc809cee76bfff7bd586e6d8f15b8e1b803607e))


### Dependencies

* Bump github.com/coder/websocket from 1.8.15 to 1.8.16 in the go group ([#73](https://github.com/Serraniel/neptide/issues/73)) ([20970ec](https://github.com/Serraniel/neptide/commit/20970ecfa3360542f46177653d0eecfeb9210da9))
* Bump github.com/nicholas-fedor/shoutrrr from 0.23.0 to 0.24.0 in the go group ([#63](https://github.com/Serraniel/neptide/issues/63)) ([3e44487](https://github.com/Serraniel/neptide/commit/3e444872c22a885e447b51c488f43a1178b52c54))
* Bump github.com/nicholas-fedor/shoutrrr from 0.25.0 to 0.25.1 in the go group ([#70](https://github.com/Serraniel/neptide/issues/70)) ([3d10b97](https://github.com/Serraniel/neptide/commit/3d10b97e60b799e7d8d71d0f7ca81ba8b8a917bd))
* Bump github.com/nicholas-fedor/shoutrrr from 0.25.1 to 0.26.0 in the go group ([#77](https://github.com/Serraniel/neptide/issues/77)) ([23c1119](https://github.com/Serraniel/neptide/commit/23c1119367f10886aae7d4c98c759778787743c5))
* Bump golang from `0a5f7fe` to `70bd7dd` ([#65](https://github.com/Serraniel/neptide/issues/65)) ([655f13b](https://github.com/Serraniel/neptide/commit/655f13b86e9ceedc7bf3c5dca260ece46191a609))
* Bump golang from `116c17d` to `8a75a68` ([#79](https://github.com/Serraniel/neptide/issues/79)) ([9a42405](https://github.com/Serraniel/neptide/commit/9a4240584430c95e08d4f7dcea262f1990577a11))
* Bump the go group across 1 directory with 2 updates ([#69](https://github.com/Serraniel/neptide/issues/69)) ([e775224](https://github.com/Serraniel/neptide/commit/e775224b75c8eeb8a0220338674990c7355f6cf6))
* Bump the go group with 3 updates ([#80](https://github.com/Serraniel/neptide/issues/80)) ([e5ada39](https://github.com/Serraniel/neptide/commit/e5ada39485e97adcd9bdc594191f57ff42cd6854))

## [0.2.0](https://github.com/Serraniel/neptide/compare/v0.1.1...v0.2.0) (2026-11-14)


### Features

* update only to images signed by the expected identity ([#57](https://github.com/Serraniel/neptide/issues/57)) ([4937ea6](https://github.com/Serraniel/neptide/commit/4937ea62129f7117272a373fb0ae9cf6d405ea86))

## [0.1.1](https://github.com/Serraniel/neptide/compare/v0.1.0...v0.1.1) (2026-11-14)


### Security

* [GHSA-cmp4-2w5r-p92r](https://github.com/Serraniel/neptide/security/advisories/GHSA-cmp4-2w5r-p92r): log injection through container and image names (low), fixed.
* [GO-2026-5932](https://pkg.go.dev/vuln/GO-2026-5932): golang.org/x/crypto updated past the unmaintained, unsafe openpgp package (upstream).

### Bug Fixes

* **deps:** golang.org/x/crypto v0.59.0 (GO-2026-5932) ([#53](https://github.com/Serraniel/neptide/issues/53)) ([17a4be9](https://github.com/Serraniel/neptide/commit/17a4be979a642423e1e77e9028ac6f2477e097d9))
* **updater:** keep names and monitor messages on one log line ([#54](https://github.com/Serraniel/neptide/issues/54)) ([6811a65](https://github.com/Serraniel/neptide/commit/6811a6594a9762d9ecf9a09c2d7f6bc11ca229ff))

## 0.1.0 (2026-11-08)


### Features

* default status page, and maintenance windows that show on status pages ([#37](https://github.com/Serraniel/neptide/issues/37)) ([bdd451a](https://github.com/Serraniel/neptide/commit/bdd451ab8c9211a8be919dfc4b1fa9259d577097))
* Docker credential helpers for private registries ([#22](https://github.com/Serraniel/neptide/issues/22)) ([7200757](https://github.com/Serraniel/neptide/commit/7200757f65c4b1f99f5b1e6c29e8ad7cd38b77cd))
* initial version ([3611f2d](https://github.com/Serraniel/neptide/commit/3611f2d28b752329e73c17b0aa79e2f1035644ae))
* **kuma:** list maintenance windows ([#39](https://github.com/Serraniel/neptide/issues/39)) ([0bca161](https://github.com/Serraniel/neptide/commit/0bca16156c677e9565b2a8c24bb1e09ca1c49d70))
* **kuma:** status-page incidents for degraded, not down, services ([#35](https://github.com/Serraniel/neptide/issues/35)) ([e6ced92](https://github.com/Serraniel/neptide/commit/e6ced9233bde11cc424593fc34d5211da0d525bd))
* maintenance windows for applying updates (neptide.window, --window) ([#24](https://github.com/Serraniel/neptide/issues/24)) ([c088a28](https://github.com/Serraniel/neptide/commit/c088a28cd08c6d55ddaebf8758a61ad9ff024b33))
* pre- and post-update hooks inside the container ([#27](https://github.com/Serraniel/neptide/issues/27)) ([1bf4b97](https://github.com/Serraniel/neptide/commit/1bf4b97d2bb30c03ab30aca94fe5dd39ad298313))
* Prometheus metrics endpoint (--metrics-listen) ([#23](https://github.com/Serraniel/neptide/issues/23)) ([68ffa8d](https://github.com/Serraniel/neptide/commit/68ffa8da6861e3b97ff0e02b66927e9e55458cfe))
* scheduled restarts behind the health gate (neptide.restart) ([#30](https://github.com/Serraniel/neptide/issues/30)) ([c8e0077](https://github.com/Serraniel/neptide/commit/c8e0077582c1eb8ca0bd53b5e29b62a9f3e13899))
* snapshot volumes before an update, restore them on rollback ([#20](https://github.com/Serraniel/neptide/issues/20)) ([a7a7875](https://github.com/Serraniel/neptide/commit/a7a7875645490c1f28d71bd394b8363950618eb4))
* titled, levelled notifications and a per-cycle digest ([#28](https://github.com/Serraniel/neptide/issues/28)) ([6017dee](https://github.com/Serraniel/neptide/commit/6017dee323a6ec8370283104351274bca03da4be))
* Uptime Kuma maintenance around container updates ([#31](https://github.com/Serraniel/neptide/issues/31)) ([915e51f](https://github.com/Serraniel/neptide/commit/915e51ff0e97f109cacf5701713a8edbb1dd8adf))


### Bug Fixes

* a container removed during a snapshot's check doesn't fail it ([#38](https://github.com/Serraniel/neptide/issues/38)) ([cb0fad7](https://github.com/Serraniel/neptide/commit/cb0fad7e0ab45c0bb8b7936529489abb08f7f252))
* keep containers that share a network namespace working across updates ([#21](https://github.com/Serraniel/neptide/issues/21)) ([59c429e](https://github.com/Serraniel/neptide/commit/59c429e9eac5ff301f90e4beb6cd911aa3a244ac))
* never update one-off docker compose run containers ([#26](https://github.com/Serraniel/neptide/issues/26)) ([3cf0678](https://github.com/Serraniel/neptide/commit/3cf0678a3d867a83ec18b908b7d8f7a892a947f4))
* update containers whose running image lost its tag ([#16](https://github.com/Serraniel/neptide/issues/16)) ([9662097](https://github.com/Serraniel/neptide/commit/9662097c5112f8d0b8bd3fe8c5240381e333905d))
