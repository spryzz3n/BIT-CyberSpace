-- Learning materials have their own levels, deliberately without a link to
-- the assessment tables: a test level can exist without materials and the
-- reverse, and changing one never touches the other.
CREATE TABLE material_levels (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    number SMALLINT UNSIGNED NOT NULL,
    title VARCHAR(200) NOT NULL,
    prerequisites VARCHAR(1000) NOT NULL DEFAULT '',
    description TEXT NOT NULL,
    published BOOLEAN NOT NULL DEFAULT FALSE,
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
    PRIMARY KEY (id),
    CONSTRAINT uq_material_levels_number UNIQUE (number)
) ENGINE = InnoDB DEFAULT CHARACTER SET = utf8mb4 COLLATE = utf8mb4_unicode_ci;

CREATE TABLE materials (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    level_id BIGINT UNSIGNED NOT NULL,
    section VARCHAR(16) NOT NULL,
    kind VARCHAR(16) NOT NULL,
    title VARCHAR(200) NOT NULL,
    url VARCHAR(2048) NOT NULL,
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
    PRIMARY KEY (id),
    CONSTRAINT chk_materials_section CHECK (section IN ('official', 'tips', 'extra')),
    CONSTRAINT chk_materials_kind CHECK (kind IN ('video', 'document', 'practice')),
    CONSTRAINT fk_materials_level FOREIGN KEY (level_id)
        REFERENCES material_levels (id) ON DELETE CASCADE
) ENGINE = InnoDB DEFAULT CHARACTER SET = utf8mb4 COLLATE = utf8mb4_unicode_ci;

-- A row means the student has marked the material as done.
CREATE TABLE material_progress (
    user_id BIGINT UNSIGNED NOT NULL,
    material_id BIGINT UNSIGNED NOT NULL,
    completed_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    PRIMARY KEY (user_id, material_id),
    CONSTRAINT fk_material_progress_user FOREIGN KEY (user_id)
        REFERENCES users (id) ON DELETE CASCADE,
    CONSTRAINT fk_material_progress_material FOREIGN KEY (material_id)
        REFERENCES materials (id) ON DELETE CASCADE
) ENGINE = InnoDB DEFAULT CHARACTER SET = utf8mb4 COLLATE = utf8mb4_unicode_ci;

INSERT INTO material_levels (id, number, title, prerequisites, description, published) VALUES
(1, 1, 'Networking, Nmap and Wireshark', 'Linux Level 1 and Level 2, Networking Level 1',
'1. Networking fundamentals: OSI and TCP/IP models, IP addresses, ports, TCP and UDP, the three-way handshake, common services (HTTP, FTP, SSH, DNS, SMB, MySQL) and how data flows in a network.
2. Nmap: host discovery, port scanning, service version detection, OS detection, TCP and UDP scans, basic NSE scripts.
3. Traffic analysis with Wireshark: packet structure, TCP flags, DNS and HTTP traffic, filtering, following a TCP stream.
4. Network enumeration: banner grabbing, misconfigured and weak services, basic brute force, the risk of exposed services.
5. Basic vulnerability identification: what a vulnerability is, CVE basics, mapping a service to a vulnerability.', TRUE),
(2, 2, 'Web security and Burp Suite', 'CyberSecurity Level 1',
'1. Web fundamentals and Burp Suite: HTTP methods, status codes, cookies and sessions, redirects, page source and DevTools, robots.txt, directory discovery, Burp Proxy, Repeater and Intruder.
2. SQL injection: WHERE clause logic, filter bypass, finding the column count with NULL, UNION-based data extraction.
3. Broken authentication: username enumeration, password brute force with Burp Intruder, insecure password reset, token validation flaws.
4. Race conditions: the TOCTOU concept, parallel requests with Burp Repeater, limit overrun.
5. Broken access control and IDOR: unprotected admin panels, IDOR in URL parameters, privilege escalation, sensitive data in the page source.
6. Service enumeration and remote access: port scanning with Nmap, anonymous FTP login, SSH access.', TRUE);

INSERT INTO materials (level_id, section, kind, title, url) VALUES
(1, 'official', 'video', 'Wireshark full course', 'https://www.youtube.com/watch?v=n4muxtqLhN4'),
(1, 'official', 'video', 'Nmap tutorial for beginners', 'https://www.youtube.com/watch?v=NtPcoDtetvk'),
(1, 'official', 'video', 'Network protocols: ARP, FTP, SMTP, HTTP, TLS, DNS, DHCP', 'https://www.youtube.com/watch?v=E5bSumTAHZE&t=239s'),
(1, 'official', 'document', 'Nmap reference guide', 'https://nmap.org/book/man.html'),
(1, 'official', 'document', 'Wireshark user interface', 'https://www.wireshark.org/docs/wsug_html_chunked/ChapterUsing.html'),
(1, 'tips', 'video', 'Learn Wireshark in 10 minutes', 'https://www.youtube.com/watch?v=lb1Dw0elw0Q'),
(1, 'tips', 'document', 'Nmap options on one page', 'https://nmap.org/book/man-briefoptions.html'),
(1, 'tips', 'document', 'Nmap cheat sheet', 'https://www.stationx.net/nmap-cheat-sheet/'),
(1, 'tips', 'document', 'Finding service versions with Nmap', 'https://nmap.org/book/man-version-detection.html'),
(1, 'tips', 'document', 'Using Nmap scripts (NSE)', 'https://nmap.org/book/nse-usage.html'),
(1, 'tips', 'document', 'Wireshark display filters', 'https://wiki.wireshark.org/DisplayFilters'),
(1, 'tips', 'document', 'Following a TCP stream in Wireshark', 'https://www.wireshark.org/docs/wsug_html_chunked/ChAdvFollowStreamSection.html'),
(1, 'extra', 'document', 'What is the OSI model?', 'https://www.cloudflare.com/learning/ddos/glossary/open-systems-interconnection-model-osi/'),
(1, 'extra', 'document', 'What is TCP/IP?', 'https://www.cloudflare.com/learning/ddos/glossary/tcp-ip/'),
(1, 'extra', 'video', 'Hosts, IP addresses and networks', 'https://www.youtube.com/watch?v=bj-Yfakjllc'),
(1, 'extra', 'video', 'Finding network vulnerabilities with Nmap', 'https://www.youtube.com/watch?v=4t4kBkMsDbQ'),
(1, 'extra', 'document', 'Nmap port scan types', 'https://nmap.org/book/man-port-scanning-techniques.html'),
(1, 'extra', 'document', 'smbclient: opening SMB shares', 'https://www.samba.org/samba/docs/current/man-html/smbclient.1.html'),
(1, 'extra', 'document', 'Hydra: testing for weak passwords', 'https://github.com/vanhauser-thc/thc-hydra'),
(1, 'extra', 'document', 'What a CVE is', 'https://www.cve.org/About/Overview'),
(1, 'extra', 'document', 'Search for known vulnerabilities (NVD)', 'https://nvd.nist.gov/vuln/search'),
(1, 'extra', 'practice', 'Sample captures to practise on', 'https://wiki.wireshark.org/SampleCaptures'),
(2, 'official', 'document', 'Getting started with Burp Suite', 'https://portswigger.net/burp/documentation/desktop/getting-started'),
(2, 'official', 'document', 'HTTP basics', 'https://developer.mozilla.org/en-US/docs/Web/HTTP'),
(2, 'official', 'document', 'SQL injection: UNION attacks', 'https://portswigger.net/web-security/sql-injection/union-attacks'),
(2, 'official', 'document', 'Authentication: password-based login', 'https://portswigger.net/web-security/authentication/password-based'),
(2, 'official', 'document', 'Password reset and other login mechanisms', 'https://portswigger.net/web-security/authentication/other-mechanisms'),
(2, 'official', 'document', 'Race conditions', 'https://portswigger.net/web-security/race-conditions'),
(2, 'official', 'document', 'Access control and privilege escalation', 'https://portswigger.net/web-security/access-control'),
(2, 'official', 'document', 'IDOR: insecure direct object references', 'https://portswigger.net/web-security/access-control/idor'),
(2, 'official', 'document', 'Information disclosure', 'https://portswigger.net/web-security/information-disclosure'),
(2, 'official', 'document', 'Nmap documentation', 'https://nmap.org/docs.html'),
(2, 'official', 'video', 'Burp Suite tutorial for beginners', 'https://www.youtube.com/watch?v=1t3jyjDQjLU'),
(2, 'official', 'video', 'HTTP crash course', 'https://www.youtube.com/watch?v=iYM2zFP3Zn0'),
(2, 'official', 'video', 'SQL injection: finding the number of columns', 'https://www.youtube.com/watch?v=umXGHbEyW5I'),
(2, 'official', 'video', 'Authentication vulnerabilities: complete guide', 'https://www.youtube.com/watch?v=mox6DL4zK7I'),
(2, 'official', 'video', 'Broken password reset lab', 'https://www.youtube.com/watch?v=GtTk78pyLPI'),
(2, 'official', 'video', 'Limit overrun race condition lab', 'https://www.youtube.com/watch?v=Zp04Gn7lsIU'),
(2, 'official', 'video', 'Broken access control: complete guide', 'https://www.youtube.com/watch?v=_jz5qFWhLcg'),
(2, 'official', 'video', 'IDOR explained', 'https://www.youtube.com/watch?v=vliEtDxQWNc'),
(2, 'official', 'video', 'Finding information disclosure', 'https://www.youtube.com/watch?v=kxLEa-OBVSM'),
(2, 'official', 'video', 'TryHackMe Nmap room walkthrough', 'https://www.youtube.com/watch?v=A18ywTjZ3TE'),
(2, 'official', 'video', 'TryHackMe Burp Suite basics walkthrough', 'https://www.youtube.com/watch?v=9EdVx5rEhcg'),
(2, 'tips', 'document', 'SQL injection cheat sheet', 'https://portswigger.net/web-security/sql-injection/cheat-sheet'),
(2, 'tips', 'document', 'Using Burp Repeater', 'https://portswigger.net/burp/documentation/desktop/tools/repeater'),
(2, 'tips', 'document', 'Sending parallel requests for race conditions', 'https://portswigger.net/burp/documentation/desktop/tools/repeater/send-group'),
(2, 'tips', 'document', 'Getting started with Burp Intruder', 'https://portswigger.net/burp/documentation/desktop/tools/intruder/getting-started'),
(2, 'tips', 'document', 'Usernames for the PortSwigger login labs', 'https://portswigger.net/web-security/authentication/auth-lab-usernames'),
(2, 'tips', 'document', 'Passwords for the PortSwigger login labs', 'https://portswigger.net/web-security/authentication/auth-lab-passwords'),
(2, 'tips', 'practice', 'Free PortSwigger labs', 'https://portswigger.net/web-security/all-labs'),
(2, 'extra', 'document', 'HTTP status codes', 'https://developer.mozilla.org/en-US/docs/Web/HTTP/Reference/Status'),
(2, 'extra', 'document', 'How cookies work', 'https://developer.mozilla.org/en-US/docs/Web/HTTP/Guides/Cookies'),
(2, 'extra', 'document', 'Inspecting requests in Chrome DevTools', 'https://developer.chrome.com/docs/devtools/network'),
(2, 'extra', 'document', 'What robots.txt is for', 'https://developers.google.com/search/docs/crawling-indexing/robots/intro'),
(2, 'extra', 'document', 'Gobuster: finding hidden directories', 'https://github.com/OJ/gobuster'),
(2, 'extra', 'document', 'Using the SSH command', 'https://www.ssh.com/academy/ssh/command'),
(2, 'extra', 'document', 'Download Burp Suite Community', 'https://portswigger.net/burp/communitydownload'),
(2, 'extra', 'document', 'OWASP Top 10', 'https://owasp.org/www-project-top-ten/'),
(2, 'extra', 'practice', 'OWASP Juice Shop', 'https://owasp.org/www-project-juice-shop/'),
(2, 'extra', 'practice', 'PortSwigger learning paths', 'https://portswigger.net/web-security/learning-paths');
