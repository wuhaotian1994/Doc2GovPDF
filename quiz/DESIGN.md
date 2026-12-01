---
name: 护理练习册
description: N3 级护理理论练习的阅读、作答与复习界面。
colors:
  teal: "#075c54"
  soft: "#e1efe8"
  wrong: "#913728"
  wrong-bg: "#f9e9e3"
  paper: "#f5f6f1"
  card: "#fffefa"
  ink: "#172d2b"
  muted: "#4c6360"
  line: "#cbd6cd"
  focus: "#ad7026"
typography:
  display:
    fontFamily: '"STIX Two Text", "Songti SC", "STSong", "SimSun", serif'
    fontSize: "clamp(50px, 5.6vw, 82px)"
    fontWeight: 600
    lineHeight: 1.17
  question:
    fontFamily: '"STIX Two Text", "Songti SC", "STSong", "SimSun", serif'
    fontSize: "clamp(21px, 2vw, 27px)"
    fontWeight: 650
    lineHeight: 1.5
  body:
    fontFamily: '"Source Sans 3", "Microsoft YaHei", "PingFang SC", system-ui, sans-serif'
    fontSize: "16px"
    lineHeight: 1.65
rounded:
  panel: "12px"
  control: "6px"
  choice: "7px"
spacing:
  choices: "9px"
  actions: "10px"
components:
  button-primary:
    backgroundColor: "{colors.teal}"
    textColor: "white"
    rounded: "{rounded.control}"
    padding: "8px 21px"
  button-secondary:
    rounded: "{rounded.control}"
    padding: "8px 21px"
  button-quiet:
    textColor: "{colors.teal}"
    rounded: "{rounded.control}"
    padding: "7px 11px"
  password-field:
    height: "49px"
    rounded: "{rounded.control}"
  question-type:
    backgroundColor: "{colors.soft}"
    textColor: "{colors.teal}"
    padding: "2px 9px"
  paper-panel:
    backgroundColor: "{colors.card}"
    rounded: "{rounded.panel}"
---

# 护理练习册视觉说明

## Overview

一屏围绕当前一项任务展开。题干、选项和解析使用可选取、可换行的文字，交卷后可从成绩页回到原题。

## Colors

灰绿色纸底托住暖白面板。深墨色用于正文，灰绿色小字用于来源和进度。主按钮、当前题号与正确反馈用青绿，错选和错误提示用砖红。判定同时写出文字，答题卡在题号旁加 ✓ 或 ×。

## Typography

首页标题、题干和大号分数使用衬线字体，中文优先使用系统可用的宋体。选项、解析和控件使用无衬线字体。选项在桌面用 18px、手机用 17px。解析正文采用 1.75 倍行高，便于连续阅读。

## Layout

主区最大宽 1120px。桌面入口将题库信息和密码框左右排列。练习页左侧作答，右侧是 258px 宽的六列答题卡，两者相距 34px。

在 800px 及以下，答题卡移至题目下方，初次进入时收起，展开后有十列。在 580px 及以下，入口也变为单栏，页面两侧各留 14px，答题卡展开为八列。成绩页居中，最大宽 720px。

## Elevation & Depth

纸面、答题卡和输入区域通过底色与细边线分层。答题反馈紧接选项，长解析会将下一步按钮向下推移。

## Shapes

单选字母用圆圈，多选字母用小圆角方框。答题卡用较粗的青绿边线标出当前题，可与正误标记同时显示。

## Components

- **入口。** 密码框内提供显示与隐藏，字段下方显示错误提示。进入按钮占满表单宽度。
- **作答。** 单选点选后立即提交，多选勾选后点击“确认答案”。提交后选项锁定，焦点移到判定文字。错题在选项下方列出作答差异与原题解析，多选细分漏选和错选。
- **成绩。** 先显示百分制得分，再列单选、多选答对数与原始得分。有错题时主按钮是“重练本卷错题”，错题题号可直接回看。全对时主按钮是“再练一卷”。
- **键盘与动效。** 按钮、输入框和可折叠标题聚焦时显示琥珀色外框。新题、反馈和成绩标题接收焦点时使用青绿外框。设备允许动效时，反馈在 150ms 内淡入。
