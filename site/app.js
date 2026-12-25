'use strict';

const select = (selector) => document.querySelector(selector);

// A static family of curves, drawn once without an animation loop.
function drawWave() {
  const ns = 'http://www.w3.org/2000/svg';
  const lines = select('#threads');
  for (let i = 0; i <= 62; i++) {
    const t = i / 62;
    const path = document.createElementNS(ns, 'path');
    path.setAttribute(
      'd',
      [
        'M0 280',
        'C90 ' + (267 - 172 * t) + ' 140 ' + (430 - 44 * t) + ' 223 ' + (302 - 173 * t),
        'S340 ' + (109 + 441 * t) + ' 460 ' + (210 + 134 * t),
        'S580 ' + (489 - 208 * t) + ' 699 ' + (240 - 86 * t),
        'S812 ' + (34 + 500 * t) + ' 1000 ' + (253 - 132 * t),
      ].join(' '),
    );
    path.setAttribute('stroke-width', i % 3 ? '1' : '1.5');
    path.setAttribute('opacity', 0.24 + 0.43 * Math.pow(Math.cos(t * 3.14), 2));
    lines.append(path);
  }
  for (let i = 1; i < 175; i++) {
    const dot = document.createElementNS(ns, 'circle');
    dot.setAttribute('cx', 95 + ((i * 147.67) % 905));
    dot.setAttribute('cy', 260 + 110 * Math.sin(i * 9.7) + 113 * Math.cos(i * 7.14));
    dot.setAttribute('r', 0.7 + (i % 8) * 0.13);
    dot.setAttribute('opacity', (i % 10) / 17);
    select('#particles').append(dot);
  }
}
drawWave();

const nav = select('#nav-links'),
  menu = select('.menu');
function showMenu(open) {
  nav.classList.toggle('open', open);
  menu.setAttribute('aria-expanded', String(open));
}
menu.onclick = () => showMenu(!nav.classList.contains('open'));
const sizes = select('#sizes'),
  font = select('#font');
function showSizes(open) {
  sizes.hidden = !open;
  font.setAttribute('aria-expanded', String(open));
}
font.onclick = () => showSizes(sizes.hidden);
for (const button of sizes.children) {
  button.onclick = () => {
    const scroll = select('.phone-scroll');
    scroll.style.setProperty('--font', Number(button.value) / 19 + 'em');
    scroll.scrollTop = 0;
    for (const option of sizes.children) option.setAttribute('aria-pressed', String(button === option));
    showSizes(false);
  };
}
document.addEventListener('click', (event) => {
  if (!menu.contains(event.target)) showMenu(false);
  if (!font.contains(event.target)) showSizes(false);
});
document.addEventListener('keydown', (event) => {
  if (event.key === 'Escape') {
    showMenu(false);
    showSizes(false);
  }
});
for (const item of document.querySelectorAll('.phone-scroll details')) {
  item.ontoggle = () => {
    if (item.open) {
      const scroller = item.parentElement;
      scroller.scrollTop +=
        item.getBoundingClientRect().bottom - scroller.getBoundingClientRect().bottom + 8;
    }
  };
}

const steps = document.querySelectorAll('.steps button');
for (const step of steps) {
  step.onclick = () => {
    for (const button of steps) {
      button.setAttribute('aria-pressed', String(step === button));
      select('#' + button.dataset.mode).hidden = button !== step;
    }
  };
}
select('a[href="#privacy"]').onclick = () => {
  select('#privacy').open = true;
};
for (const block of document.querySelectorAll('pre')) {
  const button = document.createElement('button');
  button.innerHTML = '<svg><use href="#copy"/></svg><span>复制命令</span>';
  button.setAttribute('aria-live', 'polite');
  const code = block.querySelector('code');
  let reset;
  button.onclick = async () => {
    const label = button.querySelector('span');
    try {
      await navigator.clipboard.writeText(code.textContent);
      label.textContent = '已复制';
    } catch {
      window.getSelection().selectAllChildren(code);
      label.textContent = '已选中，请手动复制';
    }
    clearTimeout(reset);
    reset = setTimeout(() => {
      label.textContent = '复制命令';
    }, 2300);
  };
  block.append(button);
}

// The demo uses public examples only. No microphone, API key or backend.
const examples = [
  [
    '你平时怎么防止卡夫卡消息被重复消费？',
    '你平时怎么防止 Kafka 消息被重复消费？',
    '我会让消费端支持幂等。比如把消息 ID 设为唯一键，在同一个事务里写消费记录和更新订单。这样重复投递也只会更新一次。',
  ],
  [
    '那如果写完记录，更新订单失败了呢？',
    '如果写完消费记录后更新订单失败，如何避免漏处理这条消息？',
    '我会把整个事务回滚，消费记录也跟着撤销。等消息再次投递时，系统就能重新处理，不会误判为已经成功。',
  ],
  [
    '请简单介绍一下你自己。',
    '请简单介绍一下你自己。',
    '我主要做 Go 后端开发，最近负责订单服务，重点是高峰期的稳定性。比如刚才聊到的消息去重，就是我在这个项目里做的。',
  ],
];
const demo = select('#demo'),
  timeline = select('#timeline');
let current = 0,
  timers = [];
function clearDemo() {
  timers.forEach(clearTimeout);
  timers = [];
}
function play(index) {
  clearDemo();
  current = index;
  timeline.replaceChildren();
  select('#another').firstChild.textContent = index === examples.length - 1 ? '回到首题' : '下一题';
  const labels = [
    '本地转写',
    index === 1 ? '上下文补全' : '校对后的问题',
    index === 2 ? '参考回答 · 基于示例简历' : '参考回答',
  ];
  examples[index].forEach((line, i) => {
    const row = document.createElement('div'),
      title = document.createElement('b'),
      text = document.createElement('p');
    title.textContent = labels[i];
    text.textContent = line;
    text.setAttribute('aria-hidden', 'true');
    row.className = 'waiting';
    row.append(title, text);
    timeline.append(row);
    timers.push(
      setTimeout(
        () => {
          row.className = '';
          text.removeAttribute('aria-hidden');
        },
        window.matchMedia('(prefers-reduced-motion: reduce)').matches ? 0 : [0, 900, 2000][i],
      ),
    );
  });
}
select('#try').onclick = () => {
  demo.showModal();
  play(0);
};
select('#close').onclick = () => demo.close();
demo.onclose = clearDemo;
demo.onclick = (event) => {
  const rect = demo.getBoundingClientRect();
  if (
    event.target === demo &&
    (event.clientX < rect.left ||
      event.clientX > rect.right ||
      event.clientY < rect.top ||
      event.clientY > rect.bottom)
  )
    demo.close();
};
select('#again').onclick = () => play(current);
select('#another').onclick = () => play((current + 1) % examples.length);
