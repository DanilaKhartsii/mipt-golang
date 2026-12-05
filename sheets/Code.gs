const layouts = {
  'Транзакции': ['Сумма', 'Категория', 'Описание', 'Дата', 'ID'],
  'Бюджеты': ['Категория', 'Лимит'],
  'Отчёт': ['С', 'По'],
};

function onOpen() {
  SpreadsheetApp.getUi().createMenu('Личные финансы')
    .addItem('Подготовить листы', 'prepareSheets')
    .addItem('Войти', 'showLogin')
    .addItem('Выйти', 'logout')
    .addSeparator()
    .addItem('Отправить выбранную транзакцию', 'sendTransaction')
    .addItem('Сохранить выбранный бюджет', 'sendBudget')
    .addItem('Получить отчёт', 'getReport')
    .addToUi();
}

function prepareSheets() {
  const book = SpreadsheetApp.getActive();
  Object.entries(layouts).forEach(([name, headers]) => {
    const sheet = book.getSheetByName(name) || book.insertSheet(name);
    const range = sheet.getRange(1, 1, 1, headers.length);
    if (sheet.getLastRow() === 0) range.setValues([headers]);
    else if (JSON.stringify(range.getValues()[0]) !== JSON.stringify(headers)) {
      throw new Error('В листе «' + name + '» уже есть данные с другими заголовками.');
    }
  });
}

function showLogin() {
  SpreadsheetApp.getUi().showModalDialog(HtmlService.createHtmlOutputFromFile('Login'), 'Вход в Gateway');
}

function login(url, loginName, password) {
  const base = String(url).trim().replace(/\/+$/, '');
  if (!/^https:\/\/[a-z\d.-]+(:\d+)?$/i.test(base)) throw new Error('Укажите HTTPS-адрес Gateway.');
  const result = fetchJSON_(base, '/api/auth/login', '', {login: loginName, password});
  PropertiesService.getUserProperties().setProperties({gateway: base, token: result.access_token});
}

function logout() {
  const props = PropertiesService.getUserProperties();
  props.deleteProperty('token');
  props.deleteProperty('gateway');
}

function fetchJSON_(base, path, token, body) {
  const options = {method: body ? 'post' : 'get', followRedirects: false, muteHttpExceptions: true};
  if (token) options.headers = {Authorization: 'Bearer ' + token};
  if (body) {
    options.contentType = 'application/json';
    options.payload = JSON.stringify(body);
  }
  const response = UrlFetchApp.fetch(base + path, options);
  const code = response.getResponseCode();
  if (code === 401) throw new Error('Требуется вход. Проверьте логин и пароль или войдите заново.');
  if (code < 200 || code >= 300) {
    let message = '';
    try { message = JSON.parse(response.getContentText()).error; } catch (_) {}
    throw new Error('HTTP ' + code + (message ? ': ' + message : ''));
  }
  return JSON.parse(response.getContentText());
}

function api_(path, body) {
  const props = PropertiesService.getUserProperties();
  if (!props.getProperty('token')) throw new Error('Выберите «Личные финансы → Войти».');
  return fetchJSON_(props.getProperty('gateway'), path, props.getProperty('token'), body);
}

function selectedRow_(name) {
  const cell = SpreadsheetApp.getActiveRange();
  if (cell.getSheet().getName() !== name || cell.getRow() < 2 || cell.getNumRows() !== 1) {
    throw new Error('Выберите одну строку данных на листе «' + name + '».');
  }
  return cell.getSheet().getRange(cell.getRow(), 1, 1, layouts[name].length);
}

function day_(value) {
  if (value instanceof Date) return Utilities.formatDate(value, SpreadsheetApp.getActive().getSpreadsheetTimeZone(), 'yyyy-MM-dd');
  if (/^\d{4}-\d{2}-\d{2}$/.test(String(value))) return String(value);
  throw new Error('Введите дату в формате ГГГГ-ММ-ДД.');
}

function sendTransaction() {
  const lock = LockService.getDocumentLock();
  lock.waitLock(5000);
  try {
    const range = selectedRow_('Транзакции');
    const [amount, category, description, date, id] = range.getValues()[0];
    if (id !== '') throw new Error('Этой строке уже присвоен ID.');
    const tx = api_('/api/transactions', {amount: Number(amount), category: String(category), description: String(description), date: day_(date)});
    range.getCell(1, 5).setValue(tx.id);
    SpreadsheetApp.flush();
  } finally { lock.releaseLock(); }
}

function sendBudget() {
  const [category, limit] = selectedRow_('Бюджеты').getValues()[0];
  api_('/api/budgets', {category: String(category), limit: Number(limit)});
  SpreadsheetApp.getActive().toast('Бюджет сохранён');
}

function getReport() {
  const sheet = SpreadsheetApp.getActive().getSheetByName('Отчёт');
  if (!sheet) throw new Error('Сначала подготовьте листы.');
  const [from, to] = sheet.getRange('A2:B2').getValues()[0].map(day_);
  const report = api_('/api/reports/summary?from=' + from + '&to=' + to);
  const rows = [['Категория', 'Расходы', 'Бюджет, %']];
  report.categories.forEach(item => rows.push([item.category.startsWith('=') ? "'" + item.category : item.category, item.total, item.budget_percent ?? '']));
  rows.push(['Итого', report.total, '']);
  const oldEnd = sheet.getLastRow();
  sheet.getRange(4, 1, rows.length, 3).setValues(rows);
  if (oldEnd > rows.length + 3) sheet.getRange(rows.length + 4, 1, oldEnd - rows.length - 3, 3).clearContent();
}
