function uid(len = 10): string {
  return crypto.randomUUID().replace(/-/g, '').slice(0, len);
}
import type { CanvasAgentOp } from '@infinite-canvas/shared/canvas/tools/types';
import { prepareCanvasAgentOps } from '@workbench/lib/canvas/canvas-agent-ops';
import { useCanvasStore } from '@workbench/stores/canvas/use-canvas-store';
import type { AiConfig } from '@workbench/stores/use-config-store';

export interface HaloWorkflowShotSpec {
  title: string;
  scaleAndCamera: string;
  imagePrompt: string;
  videoPrompt: string;
  seconds: string;
}

export interface HaloWorkflowTemplate {
  id: string;
  title: string;
  category: '电商广告' | '短剧漫剧' | '真人口播' | '品牌视觉';
  ratioLabel: '9:16 竖屏' | '16:9 横屏';
  imageSize: string;
  durationBadge: string;
  summary: string;
  accentGradient: string;
  anchorTitle: string;
  anchorGuide: string;
  anchorPrompt: string;
  scriptOutline: string;
  voiceoverText: string;
  shots: HaloWorkflowShotSpec[];
}

export const HALO_WORKFLOW_TEMPLATES: readonly HaloWorkflowTemplate[] = [
  {
    id: 'ecommerce-tea-tvc',
    title: '国风冷萃茶 15s 微距光影广告',
    category: '电商广告',
    ratioLabel: '9:16 竖屏',
    imageSize: '864x1536',
    durationBadge: '3 镜 · 15s',
    summary: '商品锚点锁死瓶身包装，扇出连线驱动冰块撞击、茶汤舒展与晨光定格三组微距镜头。',
    accentGradient: 'from-emerald-500/20 via-teal-500/10 to-transparent',
    anchorTitle: '商品锚点：青瓷冷萃茶瓶（可替换为自家产品图）',
    anchorGuide: '双击或上传替换为你自己的产品白底图/实拍图，下游 3 个镜头将自动继承该商品外观。',
    anchorPrompt:
      '东方极简磨砂青瓷玻璃冷萃茶瓶，瓶身凝结细腻冰水珠，烫金书法腰封，干净柔和影棚侧逆光，产品白底基准图，8K超清材质',
    scriptOutline:
      '【15s 电商微距 TVC 分镜总纲】\n• 视觉核心：以第 1 列「商品锚点」锁定瓶身包装，全片统一暖金晨光与清透水珠质感。\n• 镜 1（0-5s 黄金钩子）：晶莹冰块坠入玻璃杯底，高速微距飞溅。\n• 镜 2（5-10s 卖点演绎）：琥珀色冷萃茶汤在水中丝滑晕染，光斑流转。\n• 镜 3（10-15s 品牌落版）：青瓷茶瓶置于竹影石台，晨雾轻拂定格。',
    voiceoverText: '历经八小时冰水慢萃，每一口，都是山野清晨甘甜的茶香。',
    shots: [
      {
        title: '镜1：冰块坠杯高速微距',
        scaleAndCamera: '微距特写 · 高速升格推镜',
        imagePrompt:
          '与参考商品同款质感的晶莹方冰坠入通透玻璃杯瞬间，细密水珠飞溅定格，琥珀茶汤初融，9:16竖屏商业摄影，高速快门清晰水花',
        videoPrompt:
          '微距高速摄影慢动作，晶莹冰块落入杯中激起清透水花与细密气泡，金色晨光穿透液体折射光斑，镜头缓慢向前推进',
        seconds: '5',
      },
      {
        title: '镜2：冷萃茶汤丝滑舒展',
        scaleAndCamera: '近景特写 · 环绕微距运镜',
        imagePrompt:
          '参考商品青瓷冷萃茶瓶倾倒清亮琥珀色茶汤，茶汤在冰块间如丝绸般晕染，通透丁达尔光束，微距流体质感',
        videoPrompt:
          '特写环绕镜头，清澈琥珀色茶汤缓缓注入冰杯，茶叶舒展悬浮，光影在玻璃杯壁流动，质感清凉解渴',
        seconds: '5',
      },
      {
        title: '镜3：竹影晨光产品定格',
        scaleAndCamera: '中近景 · 呼吸感慢拉定格',
        imagePrompt:
          '严格保持参考图中的青瓷冷萃茶瓶外观与烫金腰封，置于湿润青石茶台，背后竹叶斑驳晨光与轻柔冷雾，高级商业海报构图',
        videoPrompt:
          '柔和晨光穿过竹叶在青瓷茶瓶表面缓缓移动，瓶身细小水珠滑落，四周薄雾轻盈流动，镜头微微拉远留出品牌呼吸感',
        seconds: '5',
      },
    ],
  },
  {
    id: 'anime-duel-dialogue',
    title: 'AI 漫剧双机位高燃对峙片段',
    category: '短剧漫剧',
    ratioLabel: '9:16 竖屏',
    imageSize: '864x1536',
    durationBadge: '4 镜 · 20s',
    summary: '主角三视图锚点先行，搭配全景建立、正反打特写与情绪爆发推镜的标准漫剧工业流。',
    accentGradient: 'from-indigo-500/20 via-sky-500/10 to-transparent',
    anchorTitle: '角色锚点：银发机能风女主 · 林夏',
    anchorGuide: '可替换为你设计的漫剧主角三视图或立绘，下游 4 个机位全部锚定同一人物五官与服装。',
    anchorPrompt:
      '二次元新海诚融合赛博动画电影质感，角色设定三视图（正面/侧面/半身特写），20岁少女林夏，银白色利落短发，幽蓝瞳孔，深灰高领机能风战术风衣配发光青色织带，线条干净锐利',
    scriptOutline:
      '【20s 漫剧高燃对峙分镜总纲】\n• 一致性控制：所有镜头引用「角色锚点：林夏」，锁死银短发与青色织带风衣。\n• 镜 1（全景建立）：霓虹天台雨夜，女主背对城市灯海伫立。\n• 镜 2（越肩反打）：女主侧颜回眸，雨水顺发梢滑落，眼神冷冽。\n• 镜 3（极特写）：幽蓝瞳孔倒映远处无人机探照灯，情绪蓄力。\n• 镜 4（低机位仰拍爆发）：风衣衣摆猎猎扬起，踏步向前冲出画面。',
    voiceoverText: '你们封锁了整座第零区，却忘了——密钥从一开始就在我手里。',
    shots: [
      {
        title: '镜1：雨夜霓虹天台远景',
        scaleAndCamera: '大远景 · 俯摇建立镜头',
        imagePrompt:
          '保持参考角色林夏的银白短发与深灰青带机能风衣，独自站在赛博都市摩天楼天台边缘背影，瓢泼大雨与冷蓝粉紫霓虹灯海，电影级景深',
        videoPrompt:
          '镜头从霓虹雨夜城市高空缓缓下摇推进至天台边缘的银发少女背影，雨丝斜织，风吹动她的深灰机能风衣下摆',
        seconds: '5',
      },
      {
        title: '镜2：侧颜回眸越肩中景',
        scaleAndCamera: '中近景 · 焦点转移微推',
        imagePrompt:
          '严格保持参考角色林夏五官、银白短发与高领机能风衣，侧身半回眸中近景，湿润发丝贴在脸颊，冷峻坚毅神情，雨夜冷蓝轮廓逆光',
        videoPrompt:
          '银发少女林夏在雨中缓缓侧头回眸看向镜头，雨水顺着下颌滴落，眼神由平静转为凌厉，背景霓虹虚化闪烁',
        seconds: '5',
      },
      {
        title: '镜3：瞳孔探照灯极特写',
        scaleAndCamera: '面部极特写 · 希区柯克急推',
        imagePrompt:
          '参考角色林夏双眼与鼻梁极特写，幽蓝色清澈瞳孔中清晰倒映出刺眼白色探照灯光束，睫毛挂着细小雨珠，高张力动画作画',
        videoPrompt:
          '镜头快速推进至少女幽蓝双眸极特写，刺眼探照灯光斑在瞳孔中掠过，瞳孔微微收缩，呼吸带出雨夜白雾',
        seconds: '5',
      },
      {
        title: '镜4：低角度踏水冲锋',
        scaleAndCamera: '低角度仰拍 · 动态跟拍',
        imagePrompt:
          '参考角色林夏全身低角度仰拍动态构图，深灰机能风衣与青色发光织带大幅扬起，脚踏天台积水溅起水花，极具爆发力的动画关键帧',
        videoPrompt:
          '低机位高速仰拍，银发少女猛然踏碎天台积水向前疾冲，风衣猎猎飞扬，青色微光划出残影，张力拉满',
        seconds: '5',
      },
    ],
  },
  {
    id: 'suspense-drama-hook',
    title: '悬疑短剧黄金 3 秒反转开场',
    category: '短剧漫剧',
    ratioLabel: '9:16 竖屏',
    imageSize: '864x1536',
    durationBadge: '3 镜 · 15s',
    summary: '电影级真人暗调质感，用倒计时特写、主角惊醒与门缝阴影三镜制造极强完播悬念。',
    accentGradient: 'from-amber-500/20 via-orange-500/10 to-transparent',
    anchorTitle: '角色锚点：青年调查记者 · 陆沉',
    anchorGuide: '锁死男主面部骨相、黑框眼镜与驼色风衣造型，确保暗光悬疑镜头不换脸。',
    anchorPrompt:
      '电影级真人写实定妆照，28岁中国青年男演员陆沉，轮廓分明，细边复古金属眼镜，深驼色羊毛风衣内搭炭黑针织衫，冷暖对比伦勃朗布光，35mm胶片颗粒质感',
    scriptOutline:
      '【15s 悬疑短剧黄金开场总纲】\n• 完播钩子：前 3 秒直接给反常视觉细节（老式怀表倒着走），瞬间抓住注意力。\n• 镜 1（反常道具特写）：桌上染血旧怀表指针逆时针跳动。\n• 镜 2（主角反应近景）：男主陆沉猛然抬头，眼镜反光映出手机陌生来电。\n• 镜 3（空间悬念拉镜）：走廊尽头安全门缓缓推开一条暖黄门缝。',
    voiceoverText: '如果时间开始倒流，千万别接三分钟前你自己打来的电话。',
    shots: [
      {
        title: '镜1：逆行怀表悬疑特写',
        scaleAndCamera: '桌面特写 · 俯拍慢推',
        imagePrompt:
          '阴暗书桌上的黄铜旧怀表特写，表盖微开，旁边散落一张模糊旧照片，冷蓝色窗外闪电光影与台灯昏黄暖光交错，悬疑电影质感',
        videoPrompt:
          '俯拍特写推进，黄铜旧怀表的秒针诡异地逆时针咔哒跳动，窗外一道冷白闪电划过照亮桌面尘埃',
        seconds: '5',
      },
      {
        title: '镜2：男主惊愕抬头近景',
        scaleAndCamera: '人物近景 · 急推面部',
        imagePrompt:
          '严格保持参考人物陆沉的面部五官、细边金属眼镜与深驼色风衣，坐在昏暗书桌前猛然抬头，镜片反射出手机屏幕幽光，额角微汗，电影暗调光影',
        videoPrompt:
          '戴细边眼镜的青年陆沉在昏暗台灯下猛然抬头看向镜头外，呼吸急促，镜片上闪过手机来电的冷光，镜头缓慢逼近',
        seconds: '5',
      },
      {
        title: '镜3：走廊门缝拉远留白',
        scaleAndCamera: '纵深中远景 · 缓慢后拉',
        imagePrompt:
          '参考人物陆沉站在幽暗公寓走廊中景背影，尽头厚重铁门悄然打开一道窄缝，刺眼暖黄光线切破黑暗地面拉出长影，希区柯克悬疑构图',
        videoPrompt:
          '对称走廊纵深镜头缓慢向后拉远，尽头房门无声推开一条细缝，强光投射在身穿驼色风衣的男主脚前，悬念定格',
        seconds: '5',
      },
    ],
  },
  {
    id: 'knowledge-talking-broll',
    title: '真人口播 + 高质感 B-Roll 带货流',
    category: '真人口播',
    ratioLabel: '9:16 竖屏',
    imageSize: '864x1536',
    durationBadge: '3 镜 · 口播对轨',
    summary: '口播音频时长主导！第一镜真人痛点引入，后两镜高审美产品 B-Roll 空镜无缝衔接。',
    accentGradient: 'from-rose-500/20 via-pink-500/10 to-transparent',
    anchorTitle: '主体锚点：极简桌面无线降噪耳机',
    anchorGuide: '替换为你的讲解商品图，自动贯穿口播主画面与 B-Roll 特写镜头。',
    anchorPrompt:
      '钛金属磨砂银头戴式无线降噪耳机，极简包豪斯工业设计，柔软米白蛋白皮耳罩，干净胡桃木桌面自然窗光参考图',
    scriptOutline:
      '【口播主导 B-Roll 混剪总纲】\n• 剪辑逻辑：使用画布顶栏「导演合成导出」时，FFmpeg 会自动按配音实际时长对齐 3 段画面。\n• 镜 1（痛点场景）：通勤地铁嘈杂环境中的佩戴特写，一键开启静谧世界。\n• 镜 2（工艺 B-Roll）：钛金属转轴与蛋白皮耳罩微距光影滑轨。\n• 镜 3（松弛感收尾）：阳光书房桌搭全景，情绪价值拉满。',
    voiceoverText:
      '每天通勤两小时，真正能让你瞬间安静下来的，不是把音量调大，而是戴上它的这一秒。',
    shots: [
      {
        title: '镜1：通勤静谧降噪切换',
        scaleAndCamera: '人物侧近景 · 浅景深追焦',
        imagePrompt:
          '都市青年在虚化的地铁车厢暖光中戴上参考图同款钛金属磨砂银头戴式耳机，闭眼享受安静，背景人群动态模糊，主体清晰锐利',
        videoPrompt:
          '双手轻轻将磨砂银头戴式耳机戴在耳畔，随着戴上动作，周围车厢光影仿佛瞬间沉静柔和，镜头轻微环绕推进',
        seconds: '5',
      },
      {
        title: '镜2：工业转轴材质滑轨',
        scaleAndCamera: '产品微距 · 水平滑轨特写',
        imagePrompt:
          '严格保持参考图钛金属磨砂银耳机与米白耳罩细节，置于深胡桃木桌面，百叶窗斜射阳光勾勒金属倒角高光，工业设计微距摄影',
        videoPrompt:
          '电动滑轨微距平移镜头，柔和阳光掠过钛金属耳机细腻喷砂表面与柔软蛋白皮耳罩，光影层次高级细腻',
        seconds: '5',
      },
      {
        title: '镜3：午后书房松弛桌搭',
        scaleAndCamera: '中景俯拍 · 温暖呼吸感',
        imagePrompt:
          '参考图同款磨砂银耳机平放在极简书房胡桃木桌面上，旁有一杯冒热气的手冲咖啡与摊开的杂志，窗外绿植摇曳午后暖阳',
        videoPrompt:
          '温暖午后阳光透过窗纱洒在桌面耳机上，旁边咖啡杯升起袅袅热气，树影轻轻晃动，氛围治愈松弛',
        seconds: '5',
      },
    ],
  },
  {
    id: 'tech-industrial-showcase',
    title: '数码硬件暗调流光发布会短片',
    category: '品牌视觉',
    ratioLabel: '16:9 横屏',
    imageSize: '1536x864',
    durationBadge: '3 镜 · 15s',
    summary: '苹果/大疆式暗调工业美学：轮廓光唤醒、精密材质掠影与悬浮落版三步曲。',
    accentGradient: 'from-cyan-500/20 via-blue-500/10 to-transparent',
    anchorTitle: '硬件锚点：全金属旗舰便携相机',
    anchorGuide: '上传你的硬件/工业产品图，一键复刻科技发布会级暗调流光大片。',
    anchorPrompt:
      '黑色阳极氧化铝全金属微单相机机身配红圈大光圈镜头，精密滚花拨盘，纯黑暗调影棚白色柔光箱线性轮廓光，16:9工业级产品渲染基准图',
    scriptOutline:
      '【16:9 数码硬件发布会短片总纲】\n• 影调基准：纯黑吸光背景 + 冷白精密轮廓线性光（Rim Light）。\n• 镜 1（光影唤醒）：黑暗中一束线性顶光扫过机身棱线。\n• 镜 2（精密细节）：镀膜镜片与金属滚花拨盘微距旋转。\n• 镜 3（悬浮全貌）：机身微悬浮缓慢旋转，光效收束定格。',
    voiceoverText: '方寸之间，重塑光影边界。全金属精密机身，为每一次快门而生。',
    shots: [
      {
        title: '镜1：暗夜线性轮廓光唤醒',
        scaleAndCamera: '特写 · 扫光揭示镜头',
        imagePrompt:
          '纯黑暗调空间中，一束冷白色锋利线性轮廓光勾勒出参考相机黑色阳极氧化铝机身顶部棱线，神秘克制的科技发布会质感，16:9宽画幅',
        videoPrompt:
          '黑暗中一道冷白线性顶光从左至右缓缓扫过黑色全金属相机机身轮廓，金属棱角高光渐次亮起，极具神秘高级感',
        seconds: '5',
      },
      {
        title: '镜2：光学镀膜与滚花微距',
        scaleAndCamera: '极微距 · 阻尼旋转推镜',
        imagePrompt:
          '参考相机大光圈镜头紫绿色多层光学镀膜与精密金属滚花拨盘极微距特写，光线在镜片内部折射出深邃星芒，8K工业摄影',
        videoPrompt:
          '微距推镜，金属滚花拨盘以精密机械质感缓缓转动一格，大光圈玻璃镜片表面流转幽兰与翠绿镀膜光晕',
        seconds: '5',
      },
      {
        title: '镜3：悬浮全貌荣耀定格',
        scaleAndCamera: '中近景 · 悬浮环绕定格',
        imagePrompt:
          '严格保持参考图全金属黑色相机完整造型，微悬浮于黑色镜面石材上方，柔和双侧轮廓光完整展现机身结构与倒影，发布会主视觉构图',
        videoPrompt:
          '黑色全金属相机在暗调空间中微悬浮并缓慢优雅转正面向镜头，底部镜面泛起柔和光晕，稳重定格',
        seconds: '5',
      },
    ],
  },
  {
    id: 'oriental-solar-poem',
    title: '东方节气 · 竹林听雨电影感短片',
    category: '品牌视觉',
    ratioLabel: '16:9 横屏',
    imageSize: '1536x864',
    durationBadge: '3 镜 · 15s',
    summary: '新中式留白美学，用器物锚点串联烟雨远山、檐下滴水与茶席焚香三组宽画幅镜头。',
    accentGradient: 'from-stone-500/20 via-amber-500/10 to-transparent',
    anchorTitle: '器物锚点：宋韵汝窑天青茶盏',
    anchorGuide: '可替换为茶器、香道、美妆瓷瓶等东方美学器物，保持全片青釉开片质感统一。',
    anchorPrompt:
      '宋代极简汝窑天青釉茶盏，温润如玉蝉翼微开片纹理，置于老榆木茶席，江南烟雨窗景柔光，16:9电影宽画幅静物基准图',
    scriptOutline:
      '【16:9 东方节气人文短片总纲】\n• 美学基调：低饱和青灰与温润木色，慢节奏固定/微移机位，拒绝杂乱炫技。\n• 镜 1（空间起兴）：江南雨雾竹林与古建飞檐滴水空镜。\n• 镜 2（器物特写）：汝窑天青盏承接清茶，热气袅袅。\n• 镜 3（意境留白）：窗前茶席远眺雨山，一缕沉香青烟升起。',
    voiceoverText: '山中何事，松花酿酒，春水煎茶。在慢下来的时光里，见天地，见自己。',
    shots: [
      {
        title: '镜1：江南烟雨飞檐滴水',
        scaleAndCamera: '中远景 · 固定电影空镜',
        imagePrompt:
          '江南微雨清晨，黛瓦木构古亭飞檐角特写，晶莹雨滴顺瓦当垂落，远景是云雾缭绕的苍翠竹海，宋画留白意境，16:9电影感',
        videoPrompt:
          '固定机位慢动作，江南细雨中屋檐水珠连成细线滴落，远处竹林在乳白色山雾中轻轻摇曳，静谧治愈',
        seconds: '5',
      },
      {
        title: '镜2：汝窑天青盏注茶微距',
        scaleAndCamera: '器物近景 · 极慢推镜',
        imagePrompt:
          '严格保持参考图宋韵汝窑天青釉茶盏与开片纹理，清亮茶汤缓缓注入盏中七分满，水汽轻柔升腾，窗外冷青雨色与室内暖烛微光交融',
        videoPrompt:
          '近景极慢推进，温热茶汤注入汝窑天青茶盏泛起细微涟漪，洁白茶雾在柔和窗光中袅袅盘旋上升',
        seconds: '5',
      },
      {
        title: '镜3：竹窗茶席焚香留白',
        scaleAndCamera: '宽画幅中景 · 缓慢横移',
        imagePrompt:
          '敞开的木格花窗前老榆木茶席，摆放着参考图中的汝窑天青茶盏与一枚黄铜香插，纤细青烟笔直上升，窗外是烟雨朦胧的远山竹林，大面积东方留白',
        videoPrompt:
          '镜头沿老榆木茶席极缓慢水平横移，天青茶盏静置，旁边一缕沉香青烟柔美飘散，窗外雨雾山色如水墨画卷',
        seconds: '5',
      },
    ],
  },
] as const;

/**
 * Clones a HaloWorkflowTemplate directly into a fully connected, Anchor-First Infinite Canvas project
 * (Column 1: Outline + Visual Anchor -> Column 2: Shot Keyframe Image Nodes -> Column 3: Shot Video + Narration Nodes)
 * and returns the newly created projectId.
 */
export function cloneWorkflowTemplateToCanvas(
  template: HaloWorkflowTemplate,
  config: AiConfig,
): string {
  const projectId = uid(12);
  const outlineId = `text-${uid(8)}`;
  const anchorId = `image-${uid(8)}`;
  const voiceNodeId = `audio-${uid(8)}`;

  const imageModel = config.imageModel || config.model || '';
  const videoModel = config.videoModel || '';
  const audioModel = config.audioModel || '';

  const ops: CanvasAgentOp[] = [
    {
      type: 'add_node',
      id: outlineId,
      nodeType: 'text',
      title: '分镜总纲与复刻指引',
      position: { x: 80, y: 80 },
      width: 360,
      height: 280,
      metadata: {
        content: `${template.scriptOutline}\n\n💡 复刻提示：${template.anchorGuide}`,
        status: 'success',
        fontSize: 14,
      },
    },
    {
      type: 'add_node',
      id: anchorId,
      nodeType: 'image',
      title: template.anchorTitle,
      position: { x: 80, y: 410 },
      metadata: {
        prompt: template.anchorPrompt,
        composerContent: template.anchorPrompt,
        size: template.imageSize,
        ...(imageModel ? { model: imageModel } : {}),
      },
    },
  ];

  template.shots.forEach((shot, idx) => {
    const rowY = 80 + idx * 380;
    const shotImgId = `image-${uid(8)}`;
    const shotVidId = `video-${uid(8)}`;

    ops.push(
      {
        type: 'add_node',
        id: shotImgId,
        nodeType: 'image',
        title: `${shot.title}（首帧图）`,
        position: { x: 560, y: rowY },
        metadata: {
          prompt: shot.imagePrompt,
          composerContent: shot.imagePrompt,
          size: template.imageSize,
          ...(imageModel ? { model: imageModel } : {}),
        },
      },
      {
        type: 'connect_nodes',
        fromNodeId: anchorId,
        toNodeId: shotImgId,
      },
      {
        type: 'add_node',
        id: shotVidId,
        nodeType: 'video',
        title: `${shot.title}（${shot.scaleAndCamera}）`,
        position: { x: 1040, y: rowY },
        metadata: {
          prompt: shot.videoPrompt,
          composerContent: shot.videoPrompt,
          seconds: shot.seconds,
          ...(videoModel ? { model: videoModel } : {}),
        },
      },
      {
        type: 'connect_nodes',
        fromNodeId: shotImgId,
        toNodeId: shotVidId,
      },
    );
  });

  if (template.voiceoverText.trim()) {
    ops.push({
      type: 'add_node',
      id: voiceNodeId,
      nodeType: 'audio',
      title: '全片口播旁白（TTS 配音）',
      position: { x: 80, y: 820 },
      metadata: {
        prompt: template.voiceoverText,
        composerContent: template.voiceoverText,
        audioVoice: config.audioVoice || 'alloy',
        audioSpeed: config.audioSpeed || '1',
        ...(audioModel ? { model: audioModel } : {}),
      },
    });
  }

  const prepared = prepareCanvasAgentOps(
    {
      projectId,
      title: template.title,
      nodes: [],
      connections: [],
      selectedNodeIds: [anchorId],
      viewport: { x: 40, y: 36, k: 0.68 },
    },
    ops,
  );

  return useCanvasStore.getState().importProject({
    id: projectId,
    title: template.title,
    nodes: prepared.snapshot.nodes,
    connections: prepared.snapshot.connections,
    viewport: { x: 40, y: 36, k: 0.68 },
  });
}
