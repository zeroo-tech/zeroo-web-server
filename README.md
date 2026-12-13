# zeroo-web-server

**智能物联（AIoT）云端控制面**

让设备接入简单化、模型化，提供多源归一化异构设备接入能力。

![zeroo-web-server 在整体架构中的位置（云端控制层）](docs/assets/zeroo-web-server.svg)

---

## 这是什么

zeroo-tech 是我们自己做的一套视频物联底座。设备照常接进来，录像在边缘落盘，Web 后台和桌面客户端各自取流。控制面和媒体面分开跑，云端只做调度，不搬运视频。

说白了：装起来能用，接设备不折腾，加协议不用改主程序。

## 有哪些东西

| 组件 | 在哪 | 干什么 |
| --- | --- | --- |
| **zeroo-web-server** | 云端 | 设备建模、通道管理、录像编排、鉴权、REST API（Go） |
| **zeroo-media-fusion** | 边缘 | ZMS 流媒体分发、ZCS 录像存储、zero-agent 私有插件宿主 |
| **zeroo-client** | 多端 | Web 管理台、Windows 桌面客户端，预览 / 回放 / 云台 |
| **zeroo-smart-device** | 端侧 | GB28181、ONVIF 摄像机，自研 IPC，边缘传感器 |

链路是通的：设备 → 边缘 → 云端调度 → 客户端，任何一跳都能单独替换。

