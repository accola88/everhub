import json, sys, os, collections
LANGDIR = sys.argv[1]
KEYS = ['cl.unavailable', 'cl.openClassic', 'cl.bandLabel', 'cl.parts', 'cl.leds', 'cl.empty', 'cl.effectHint', 'cl.members', 'cl.leave',
        'cl.joining', 'cl.noMembers', 'cl.canJoin', 'cl.join', 'cl.note', 'light.clusterOpen']
T = {
'de': ['Diese EverHub-Version gibt den Cluster nicht über die API aus.', 'In klassischer Ansicht öffnen', 'Vorschau aller {n} Cluster-LEDs', '{n} Module', '{n} LEDs',
       'Noch kein Gerät im Cluster. Füge unten Geräte hinzu.', 'Läuft der Reihe nach über alle LEDs der Mitglieder', 'Mitglieder', 'Entfernen', 'Wird verbunden …', 'Keine Mitglieder',
       'Können beitreten', 'Hinzufügen', 'Solange ein Gerät im Cluster ist, steuert der Cluster seine Beleuchtung. Die Reihenfolge ergibt sich daraus, wann die Geräte beigetreten sind.', 'Cluster öffnen'],
'en': ['This EverHub version does not provide the cluster through its API.', 'Open in classic view', 'Preview of all {n} cluster LEDs', '{n} modules', '{n} LEDs',
       'No device in the cluster yet. Add devices below.', 'Runs across the LEDs of all members, one after another', 'Members', 'Remove', 'Joining …', 'No members',
       'Can join', 'Add', 'While a device is in the cluster, the cluster drives its lighting. The order follows when the devices joined.', 'Open cluster'],
'fr': ["Cette version d'EverHub ne fournit pas le cluster via son API.", 'Ouvrir en vue classique', 'Aperçu des {n} LED du cluster', '{n} modules', '{n} LED',
       'Aucun appareil dans le cluster pour le moment. Ajoutez des appareils ci-dessous.', "Parcourt les LED de tous les membres, l'une après l'autre", 'Membres', 'Retirer', 'Connexion …', 'Aucun membre',
       'Peuvent rejoindre', 'Ajouter', "Tant qu'un appareil est dans le cluster, c'est le cluster qui pilote son éclairage. L'ordre suit le moment où les appareils l'ont rejoint.", 'Ouvrir le cluster'],
'pt-BR': ['Esta versão do EverHub não fornece o cluster pela API.', 'Abrir na visão clássica', 'Prévia de todos os {n} LEDs do cluster', '{n} módulos', '{n} LEDs',
       'Nenhum dispositivo no cluster ainda. Adicione dispositivos abaixo.', 'Percorre os LEDs de todos os membros, um após o outro', 'Membros', 'Remover', 'Entrando …', 'Nenhum membro',
       'Podem entrar', 'Adicionar', 'Enquanto um dispositivo está no cluster, o cluster controla a iluminação dele. A ordem segue a entrada dos dispositivos.', 'Abrir cluster'],
'hr': ['Ova verzija EverHuba ne daje klaster putem API-ja.', 'Otvori u klasičnom prikazu', 'Pregled svih {n} LED-ica klastera', '{n} modula', '{n} LED-ica',
       'Još nema uređaja u klasteru. Dodajte uređaje ispod.', 'Ide redom preko LED-ica svih članova', 'Članovi', 'Ukloni', 'Povezivanje …', 'Nema članova',
       'Mogu se pridružiti', 'Dodaj', 'Dok je uređaj u klasteru, klaster upravlja njegovim osvjetljenjem. Redoslijed prati kada su se uređaji pridružili.', 'Otvori klaster'],
'ru': ['Эта версия EverHub не отдаёт кластер через API.', 'Открыть в классическом виде', 'Предпросмотр всех {n} светодиодов кластера', 'Модулей: {n}', 'Светодиодов: {n}',
       'В кластере пока нет устройств. Добавьте их ниже.', 'Проходит по светодиодам всех участников по очереди', 'Участники', 'Убрать', 'Подключение …', 'Нет участников',
       'Могут присоединиться', 'Добавить', 'Пока устройство в кластере, его подсветкой управляет кластер. Порядок зависит от того, когда устройства присоединились.', 'Открыть кластер'],
'sv': ['Den här versionen av EverHub ger inte ut klustret via API:t.', 'Öppna i klassisk vy', 'Förhandsvisning av alla {n} kluster-LED:ar', '{n} moduler', '{n} LED:ar',
       'Ingen enhet i klustret än. Lägg till enheter nedan.', 'Går över alla medlemmars LED:ar i tur och ordning', 'Medlemmar', 'Ta bort', 'Ansluter …', 'Inga medlemmar',
       'Kan gå med', 'Lägg till', 'Så länge en enhet är med i klustret styr klustret dess belysning. Ordningen följer när enheterna gick med.', 'Öppna klustret'],
'es': ['Esta versión de EverHub no ofrece el clúster a través de la API.', 'Abrir en vista clásica', 'Vista previa de los {n} LED del clúster', '{n} módulos', '{n} LED',
       'Aún no hay dispositivos en el clúster. Añade dispositivos abajo.', 'Recorre los LED de todos los miembros, uno tras otro', 'Miembros', 'Quitar', 'Uniendo …', 'Sin miembros',
       'Pueden unirse', 'Añadir', 'Mientras un dispositivo está en el clúster, el clúster controla su iluminación. El orden depende de cuándo se unieron los dispositivos.', 'Abrir clúster'],
'it': ["Questa versione di EverHub non fornisce il cluster tramite l'API.", 'Apri nella vista classica', 'Anteprima di tutti i {n} LED del cluster', '{n} moduli', '{n} LED',
       'Ancora nessun dispositivo nel cluster. Aggiungi i dispositivi qui sotto.', 'Scorre sui LED di tutti i membri, uno dopo l’altro', 'Membri', 'Rimuovi', 'Collegamento …', 'Nessun membro',
       'Possono unirsi', 'Aggiungi', "Finché un dispositivo è nel cluster, è il cluster a gestirne l'illuminazione. L'ordine segue il momento in cui i dispositivi si sono uniti.", 'Apri cluster'],
'nl': ['Deze versie van EverHub geeft het cluster niet via de API.', 'Openen in klassieke weergave', 'Voorbeeld van alle {n} cluster-leds', '{n} modules', '{n} leds',
       'Nog geen apparaat in het cluster. Voeg hieronder apparaten toe.', 'Loopt na elkaar over de leds van alle leden', 'Leden', 'Verwijderen', 'Verbinden …', 'Geen leden',
       'Kunnen meedoen', 'Toevoegen', 'Zolang een apparaat in het cluster zit, stuurt het cluster de verlichting ervan. De volgorde volgt wanneer de apparaten zijn toegevoegd.', 'Cluster openen'],
'pl': ['Ta wersja EverHub nie udostępnia klastra przez API.', 'Otwórz w widoku klasycznym', 'Podgląd wszystkich {n} diod klastra', 'Moduły: {n}', 'Diody: {n}',
       'W klastrze nie ma jeszcze urządzeń. Dodaj je poniżej.', 'Przechodzi kolejno przez diody wszystkich członków', 'Członkowie', 'Usuń', 'Dołączanie …', 'Brak członków',
       'Mogą dołączyć', 'Dodaj', 'Dopóki urządzenie jest w klastrze, klaster steruje jego podświetleniem. Kolejność wynika z tego, kiedy urządzenia dołączyły.', 'Otwórz klaster'],
'tr': ['Bu EverHub sürümü kümeyi API üzerinden vermiyor.', 'Klasik görünümde aç', 'Kümedeki {n} LED’in önizlemesi', '{n} modül', '{n} LED',
       'Kümede henüz cihaz yok. Aşağıdan cihaz ekleyin.', 'Tüm üyelerin LED’leri üzerinde sırayla ilerler', 'Üyeler', 'Çıkar', 'Katılıyor …', 'Üye yok',
       'Katılabilir', 'Ekle', 'Bir cihaz kümedeyken aydınlatmasını küme yönetir. Sıra, cihazların katılma zamanına göre belirlenir.', 'Kümeyi aç'],
'cs': ['Tato verze EverHub neposkytuje cluster přes API.', 'Otevřít v klasickém zobrazení', 'Náhled všech {n} LED clusteru', 'Moduly: {n}', 'LED: {n}',
       'V clusteru zatím není žádné zařízení. Přidejte zařízení níže.', 'Prochází postupně LED všech členů', 'Členové', 'Odebrat', 'Připojování …', 'Žádní členové',
       'Mohou se připojit', 'Přidat', 'Dokud je zařízení v clusteru, řídí jeho osvětlení cluster. Pořadí odpovídá tomu, kdy se zařízení připojila.', 'Otevřít cluster'],
'uk': ['Ця версія EverHub не віддає кластер через API.', 'Відкрити в класичному вигляді', 'Попередній перегляд усіх {n} світлодіодів кластера', 'Модулів: {n}', 'Світлодіодів: {n}',
       'У кластері ще немає пристроїв. Додайте їх нижче.', 'Проходить по світлодіодах усіх учасників по черзі', 'Учасники', 'Прибрати', 'Підключення …', 'Немає учасників',
       'Можуть приєднатися', 'Додати', 'Поки пристрій у кластері, його підсвічуванням керує кластер. Порядок залежить від того, коли пристрої приєдналися.', 'Відкрити кластер'],
'zh-CN': ['此 EverHub 版本不通过 API 提供集群。', '在经典视图中打开', '集群全部 {n} 个 LED 的预览', '{n} 个模块', '{n} 个 LED',
       '集群中还没有设备。请在下方添加设备。', '依次经过所有成员的 LED', '成员', '移除', '正在加入 …', '没有成员',
       '可加入', '添加', '设备在集群中时，其灯光由集群控制。顺序取决于设备加入的先后。', '打开集群'],
'ja': ['この EverHub のバージョンは API でクラスターを提供していません。', 'クラシック表示で開く', 'クラスターの全 {n} 個の LED のプレビュー', '{n} モジュール', '{n} 個の LED',
       'クラスターにはまだデバイスがありません。下から追加してください。', 'すべてのメンバーの LED を順番に流れます', 'メンバー', '外す', '参加中 …', 'メンバーなし',
       '参加できるデバイス', '追加', 'クラスターに入っている間、デバイスのライティングはクラスターが制御します。順番は参加した順です。', 'クラスターを開く'],
'ko': ['이 EverHub 버전은 API로 클러스터를 제공하지 않습니다.', '클래식 보기로 열기', '클러스터 LED {n}개 전체 미리보기', '모듈 {n}개', 'LED {n}개',
       '아직 클러스터에 장치가 없습니다. 아래에서 장치를 추가하세요.', '모든 멤버의 LED를 차례로 지나갑니다', '멤버', '제거', '참여 중 …', '멤버 없음',
       '참여 가능', '추가', '장치가 클러스터에 있는 동안에는 클러스터가 조명을 제어합니다. 순서는 장치가 참여한 순서를 따릅니다.', '클러스터 열기'],
}
for code, vals in T.items():
    assert len(vals) == len(KEYS), (code, len(vals))
    for k, v in zip(KEYS, vals):
        if '{n}' in T['en'][KEYS.index(k)]: assert '{n}' in v, (code, k)
    p = os.path.join(LANGDIR, f'{code}.json')
    d = json.load(open(p, encoding='utf-8'), object_pairs_hook=collections.OrderedDict)
    for k, v in zip(KEYS, vals): d[k] = v
    with open(p, 'w', encoding='utf-8') as f: json.dump(d, f, ensure_ascii=False, indent=2); f.write('\n')
print('ok')
