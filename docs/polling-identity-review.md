# Philips Hue 轮询与原绑定兼容评审（非正式发行）

- 保留已存在的 `philips-hue` 插件、遥测及设备号码。一个确认租户/接入点、相同规范化连接和应用密钥的30个灯，同轮合并一次完整列表读取。跨租户、跨接入点、密钥变化、缺少权威记录分别取样；每轮刷新，不以旧成功响应填补失败。未改 MQTT 设备绑定和独立回读安全条件。
- 官方2025年6月4日公告说明8月1日后新固件仅允许TLS；[厂商公告](https://developers.meethue.com/)；[本地API版本与HTTPS区别](https://developers.meethue.com/new-hue-api/)；[Bridge Pro迁移说明](https://www.philips-hue.com/en-us/support/article/how-to-upgrade-to-the-hue-bridge-pro/000010)。本地证书身份验证文档需登录，尚未核实设备证书根及实际CN/SAN。不得忽略证书校验、将任意不可信证书当作桥身份或使用代认证；不假称所有网桥固件可安装。
- 已有发现ID=字面base_url+灯uniqueid；尾斜线、HTTP→HTTPS、重新分配IP都会变化。旧绑定不能自动删除或换ID。需先验证厂商支持TLS及稳定的真实桥身份，维护方提供受权威租户接入点保护的历史迁移（需测试连续历史、相同桥换IP/密钥及新桥拒绝），再允许修订。新网桥/Bridge Pro迁移另行显式确认，不凭名称或灯ID猜测。
- 本候选仅改轮询效率，既有ID算法不变。真实平台隔离、实际灯和新版固件、证书及正式签名安装未完成；不要上架新版本或覆盖原1.0.0。现有只读灯状态，非传感器、v2 API或控制。
