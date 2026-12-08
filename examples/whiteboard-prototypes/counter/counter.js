let count = 0;
const output = document.querySelector('#count');
document.querySelector('#add').addEventListener('click', () => { output.value = String(++count); });
document.querySelector('#reset').addEventListener('click', () => { count = 0; output.value = '0'; });
