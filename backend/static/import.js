// 导入 fgo-stat-exporter 导出的统计 JSON（https://github.com/ayamedog/fgo-stat-exporter）。
// 文件只在浏览器内解析，不会上传到服务器。
const MASH_ID = 800100;
let IMPORT_ACCOUNT = null;

function parseAccountExport(text) {
    let root;
    try {
        root = JSON.parse(text.replace(/^\uFEFF/, ''));
    } catch (e) {
        throw new Error('文件不是有效的 JSON');
    }
    const tables = root?.cache?.replaced;
    if (!Array.isArray(tables?.userSvt) || !Array.isArray(tables?.userSvtCollection)) {
        throw new Error('未找到从者数据，请选择 fgo-stat-exporter 导出的统计 JSON');
    }
    // 国服、日服好友码长度不同（日服9位），与导出工具的判断方式一致
    const game = tables.userGame?.[0] || {};
    const server = String(game.friendCode ?? '').length === 9 ? 'JP' : 'CN';

    // 灵基保管室中的从者同样视为已拥有
    const owned = new Set([...tables.userSvt, ...(tables.userSvtStorage || [])].map(row => Number(row.svtId)));
    const bonds = new Map();
    tables.userSvtCollection.forEach(row => {
        if (row.friendshipRank == null || row.friendshipExceedCount == null) return;
        const id = Number(row.svtId);
        const rank = Number(row.friendshipRank);
        // 上限 = 基础上限 + 梦火提升次数；玛修的基础上限为5
        const cap = (id === MASH_ID ? 5 : 10) + Number(row.friendshipExceedCount);
        bonds.set(id, { rank, full: rank >= cap });
    });
    // 旧版导出可能没有冠位表，此时为null，导入时保留现有名单
    const grand = Array.isArray(tables.userSvtGrand)
        ? new Set(tables.userSvtGrand.filter(row => Number(row.grandSvt) === 1).map(row => Number(row.svtId)))
        : null;
    return { name: String(game.name ?? ''), server, owned, bonds, grand };
}

function classifyAccountServants(account) {
    const unavailable = new Set(account.server === 'CN' ? ALL_DATA.cnUnavailable : []);
    const result = { owned: [], missing: [], full: [], bond15: [], grand: [] };
    ALL_DATA.servants.forEach(({ id }) => {
        if (unavailable.has(id)) return;
        if (!account.owned.has(id)) {
            result.missing.push(id);
            return;
        }
        result.owned.push(id);
        if (account.grand?.has(id)) result.grand.push(id);
        const bond = account.bonds.get(id);
        if (!bond) return;
        // 15绊从者即使已满也能提供全队加成，单独归类
        if (bond.rank >= 15) result.bond15.push([id, bond.full]);
        else if (bond.full) result.full.push(id);
    });
    return result;
}

function openImportModal() {
    IMPORT_ACCOUNT = null;
    document.getElementById('import-file').value = '';
    document.getElementById('import-options').hidden = true;
    document.getElementById('btn-import-apply').disabled = true;
    document.getElementById('import-modal').showModal();
}

async function handleImportFile(input) {
    const options = document.getElementById('import-options');
    const applyBtn = document.getElementById('btn-import-apply');
    IMPORT_ACCOUNT = null;
    options.hidden = true;
    applyBtn.disabled = true;
    const file = input.files[0];
    if (!file) return;
    try {
        const account = parseAccountExport(await file.text());
        if (input.files[0] !== file) return;
        const groups = classifyAccountServants(account);
        IMPORT_ACCOUNT = { account, groups };
        document.getElementById('import-summary').textContent =
            `${account.name || '未命名账号'}（${account.server === 'JP' ? '日服' : '国服'}），已拥有 ${groups.owned.length} 位从者`;
        document.getElementById('import-missing-count').textContent = groups.missing.length;
        document.getElementById('import-full-count').textContent = groups.full.length;
        document.getElementById('import-bond15-count').textContent = groups.bond15.length;
        document.getElementById('import-grand-count').textContent = account.grand ? groups.grand.length : '文件中没有';
        document.getElementById('import-grand').disabled = !account.grand;
        options.hidden = false;
        applyBtn.disabled = false;
    } catch (error) {
        input.value = '';
        showFlash(`导入失败：${error.message}`, 'error', 6000);
    }
}

function applyImport() {
    if (!IMPORT_ACCOUNT) return;
    const { account, groups } = IMPORT_ACCOUNT;
    const checked = id => document.getElementById(id).checked;

    const serverSelect = document.getElementById('server-select');
    if (serverSelect.value !== account.server) {
        serverSelect.value = account.server;
        serverSelect.dispatchEvent(new Event('change'));
    }

    if (checked('import-replace')) SELECTIONS.excludeSvt.clear();
    const excluded = [
        ...(checked('import-missing') ? groups.missing : []),
        ...(checked('import-full') ? groups.full : [])
    ];
    excluded.forEach(id => SELECTIONS.excludeSvt.add(id));
    if (checked('import-bond15')) {
        groups.bond15.forEach(([id, full]) => {
            removeOppositeSelection('svt', 'bond15', id);
            SELECTIONS.bond15.set(id, full);
        });
    }
    if (account.grand && checked('import-grand')) SELECTIONS.grandSvt = new Set(groups.grand);
    // 必选从者优先于导入的排除项
    const kept = excluded.filter(id => SELECTIONS.includeSvt.has(id)).length;
    normalizeSelectionConflicts();

    ['include', 'exclude', 'bond15', 'grand'].forEach(list => renderSelectionList('svt', list));
    saveState();
    document.getElementById('import-modal').close();
    showFlash(
        `导入完成，当前共排除 ${SELECTIONS.excludeSvt.size} 位从者` + (kept ? `；${kept} 位必选从者未排除` : ''),
        'success'
    );
}
