// Fixtures only. The client gets the public request and starting files.
export const tasks = {
  clamp: {
    prompt: '在 numbers.mjs 里新增导出函数 clamp(value, low, high)，把 value 限制在闭区间 [low, high] 内，区间内的值保持原样。如果 low 大于 high 就抛出 RangeError。',
    files: {},
    entry: 'numbers.mjs',
    fn: 'clamp',
    reference: 'export function clamp(n, lo, hi) { if (lo > hi) throw new RangeError(); if (n < lo) return lo; if (n > hi) return hi; return n; }',
    faults: [['equal-bounds', 'lo > hi', 'lo >= hi'], ['lower-bound', 'if (n < lo) return lo;', ''],
      ['upper-bound', 'if (n > hi) return hi;', '']],
    checks: [[[5,0,10],5], [[-1,0,10],0], [[11,0,10],10], [[0,0,10],0],
      [[10,0,10],10], [[2,3,3],3], [[4.5,4,5],4.5], [[1,10,0],'RangeError']],
  },
  batches: {
    prompt: '修复 batches.mjs 的 batches(items, size)。当前会丢最后一批。按原顺序分组，末尾不足一组也保留，整除时不能多出空组。空数组返回空数组，size 不是正整数时抛 RangeError。不要修改传入的数组。',
    files: { 'batches.mjs': `export function batches(items, size) {
  if (!Number.isInteger(size) || size < 1) throw new RangeError();
  const groups = [];
  for (let i = 0; i + size < items.length; i += size) {
    groups.push(items.slice(i, i + size));
  }
  return groups;
}
` },
    entry: 'batches.mjs',
    fn: 'batches',
    reference: `export function batches(a,k){
      if(!Number.isInteger(k)||k<1) throw new RangeError();
      const b=[]; for(let i=0;i<a.length;i+=k) b.push(a.slice(i,i+k)); return b;
    }`,
    faults: [['partial', 'i<a.length', 'i+k<=a.length'], ['extra-empty', 'i<a.length', 'i<=a.length'],
      ['input-mutation', 'return b;', 'a.length=0;return b;']],
    checks: [[[[1,2,3],2],[[1,2],[3]]], [[[1,2,3,4],2],[[1,2],[3,4]]], [[[],2],[]],
      [[[0],7],[[0]]], [[['x','x'],1],[['x'],['x']]], ...[0,-1,1.5,'2'].map(k=>[[[1],k],'RangeError'])],
  },
  shipping: {
    prompt: '把 web.mjs 和 kiosk.mjs 重复的运费计算提取到 shipping.mjs，导出 shippingFee(cents, member)，两个原入口都调用它。保留原来的导出名称和行为，会员或商品满 5000 分免运费，其余收 600 分。',
    files: {
      'web.mjs': 'export const webFee = (cents, member) => member || cents >= 5000 ? 0 : 600;\n',
      'kiosk.mjs': 'export function kioskFee(cents, member) { if (member || cents >= 5000) return 0; return 600; }\n',
    },
    entry: 'shipping.mjs',
    fn: 'shippingFee',
    adapters: { 'web.mjs': 'webFee', 'kiosk.mjs': 'kioskFee' },
    reference: 'export const shippingFee = (n,vip) => vip || n >= 5000 ? 0 : 600;',
    faults: [['exact-threshold', '>=', '>'], ['membership', 'vip ||', 'false ||'], ['fee', '600', '500']],
    checks: [[[4999,false],600], [[5000,false],0], [[5001,false],0], [[1,true],0], [[0,false],600]],
  },
  checkout: {
    prompt: '新增 checkout.mjs，导出 checkout(items, percent, coupon)，金额都按分。items 每项含 price 和 quantity。先合计，再按 percent 打折并向下取整，再减 coupon，最低 0。优惠后的商品金额满 5000 免运费，不足加 600；空购物车直接返回 0。返回最终应付金额。percent 超出 0 到 100 时抛 RangeError，不能修改入参。',
    files: {},
    entry: 'checkout.mjs',
    fn: 'checkout',
    reference: `export function checkout(a,p,c){
      if(!Number.isFinite(p)||p<0||p>100)throw new RangeError();
      if(a.length===0)return 0;
      const sum=a.reduce((s,x)=>s+x.price*x.quantity,0);
      const [mantissa,exponent]=p.toExponential().split('e');
      const [whole,part='']=mantissa.split('.');
      const scale=10n**BigInt(2+part.length-Number(exponent));
      const rate=scale-BigInt(whole+part);
      const net=Math.max(0,Number(BigInt(sum)*rate/scale)-c);
      return net+(net>=5000?0:600);
    }`,
    faults: [['rounding', '*rate/scale', '*rate/scale+(BigInt(sum)*rate%scale===0n?0n:1n)'], ['threshold', 'net>=5000', 'net>5000'],
      ['coupon-order', 'BigInt(sum)*rate/scale)-c', 'BigInt(sum-c)*rate/scale)']],
    checks: [
      [[[],0,0],0], [[[ {price:199,quantity:1} ],15,0],769],
      [[[{price:3000,quantity:2}],10,400],5000], [[[{price:3000,quantity:2}],10,401],5599],
      [[[{price:900,quantity:2},{price:1200,quantity:1}],50,300],1800],
      [[[{price:40,quantity:1}],0,200],600], [[[{price:200,quantity:3}],100,0],600],
      ...[-1,101].map(p=>[[[{price:1,quantity:1}],p,0],'RangeError']),
    ],
  },
};

export const matrix = Object.keys(tasks).flatMap((task, i) =>
  [...['ABC','BCA','CAB','CBA'][i]].map(arm => ({ task, arm })));

// 开发前只交给 Rex 两个端点和显式关系。具体中间值由产品生成，逐项真值留在评测端。
export function exampleContract(task) {
  if (task !== 'checkout') return independentExamples(task);
  const { entry: file, fn } = tasks[task];
  return [{ file, export: fn, args: [[{ price: 1000, quantity: 1 }], 0, 0], expected: 1600,
    linearTo: { argument: 1, input: 100, expected: 600 } }];
}

// 与事后评分的 checks 分开。只用整数推导预期值，开发会话不参与生成。
export function independentExamples(task) {
  const { entry: file, fn } = tasks[task];
  const cases = [];
  const add = (args, expected) => cases.push({ file, export: fn, args, expected });
  if (task === 'checkout') {
    for (let tenth = 0; tenth <= 1000; tenth++) {
      const price = 1000;
      const net = Math.floor(price * (1000 - tenth) / 1000);
      add([[{ price, quantity: 1 }], tenth / 10, 0], net + 600);
    }
  } else if (task === 'clamp') {
    for (const n of [-3, 0, 0.5]) {
      for (const value of [n - 1, n, n + 1]) add([value, n, n], n);
    }
    cases.push({ file, export: fn, args: [1, 1, 0], throws: 'RangeError' });
  } else if (task === 'batches') {
    for (const size of [1, 2, 4]) {
      for (const count of [2 * size - 1, 2 * size, 2 * size + 1]) {
        const values = Array.from({ length: count }, (_, i) => i);
        const groups = [];
        for (const value of values) (groups[Math.floor(value / size)] ??= []).push(value);
        add([values, size], groups);
      }
    }
  } else if (task === 'shipping') {
    for (const member of [true, false]) for (const cents of [4998, 4999, 5000, 5001]) {
      add([cents, member], member || cents >= 5000 ? 0 : 600);
    }
  }
  return cases;
}
