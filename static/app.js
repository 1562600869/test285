let currentUser = null;
let currentContestId = null;

function getCookie(name) {
    const value = `; ${document.cookie}`;
    const parts = value.split(`; ${name}=`);
    if (parts.length === 2) return parts.pop().split(';').shift();
}

function checkAuth() {
    const userId = getCookie('user_id');
    const username = getCookie('username');
    if (userId && username) {
        currentUser = { id: parseInt(userId), username: username };
        updateUserInfo();
        showContests();
        document.getElementById('create-link').style.display = 'inline';
    } else {
        document.getElementById('auth-form').style.display = 'block';
        document.getElementById('content').innerHTML = '';
    }
}

function updateUserInfo() {
    const userInfo = document.getElementById('user-info');
    if (currentUser) {
        userInfo.innerHTML = `Welcome, ${currentUser.username} <button onclick="logout()">Logout</button>`;
    } else {
        userInfo.innerHTML = '';
    }
}

function login() {
    const username = document.getElementById('username').value;
    const password = document.getElementById('password').value;
    
    fetch('/api/login', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ username, password })
    }).then(res => res.json()).then(data => {
        if (data.status === 'ok') {
            currentUser = { id: data.user_id, username: data.username };
            updateUserInfo();
            document.getElementById('auth-form').style.display = 'none';
            document.getElementById('create-link').style.display = 'inline';
            showContests();
        }
    }).catch(err => alert('Login failed'));
}

function register() {
    const username = document.getElementById('username').value;
    const password = document.getElementById('password').value;
    
    fetch('/api/register', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ username, password })
    }).then(res => res.json()).then(data => {
        alert('Registration successful, please login');
    }).catch(err => alert('Registration failed'));
}

function logout() {
    document.cookie = 'user_id=; path=/; expires=Thu, 01 Jan 1970 00:00:01 GMT';
    document.cookie = 'username=; path=/; expires=Thu, 01 Jan 1970 00:00:01 GMT';
    currentUser = null;
    updateUserInfo();
    document.getElementById('auth-form').style.display = 'block';
    document.getElementById('content').innerHTML = '';
    document.getElementById('create-link').style.display = 'none';
}

function showContests() {
    fetch('/api/contests')
        .then(res => res.json())
        .then(contests => {
            let html = '<h2>Contests</h2>';
            contests.forEach(c => {
                const startTime = new Date(c.start_time);
                const endTime = new Date(c.end_time);
                const now = new Date();
                let status = 'Upcoming';
                if (now >= startTime && now <= endTime) status = 'Running';
                else if (now > endTime) status = 'Ended';
                
                html += `
                <div class="contest-card">
                    <h3>${c.title}</h3>
                    <p>Start: ${startTime.toLocaleString()}</p>
                    <p>End: ${endTime.toLocaleString()}</p>
                    <p>Status: ${status}</p>
                    <button onclick="enterContest(${c.id})">Enter Contest</button>
                </div>
                `;
            });
            document.getElementById('content').innerHTML = html;
        });
}

function enterContest(contestId) {
    currentContestId = contestId;
    fetch(`/api/contests/${contestId}`)
        .then(res => res.json())
        .then(data => {
            const contest = data.contest;
            const problems = data.problems;
            const started = data.started;
            
            let html = `
            <h2>${contest.title}</h2>
            <div class="problem-list">
                <h3>Problems</h3>
            `;
            
            problems.forEach(p => {
                const diffClass = `difficulty-${p.difficulty.toLowerCase()}`;
                html += `
                <div class="problem-item">
                    <div>
                        <div class="problem-title">${p.id}. ${p.title}</div>
                        <div class="problem-meta ${diffClass}">${p.difficulty} | ${p.score} pts</div>
                    </div>
                    <button onclick="showProblem(${p.id})">Solve</button>
                </div>
                `;
            });
            
            html += `</div>`;
            
            if (started) {
                html += `
                <button onclick="showRank()" style="margin-bottom:20px;">Show Rankings</button>
                <button onclick="showSubmissions()" style="margin-bottom:20px; margin-left:10px;">My Submissions</button>
                `;
            }
            
            document.getElementById('content').innerHTML = html;
        });
}

function showProblem(problemId) {
    fetch(`/api/problems/${problemId}`)
        .then(res => res.json())
        .then(p => {
            const diffClass = `difficulty-${p.difficulty.toLowerCase()}`;
            const html = `
            <h2>${p.id}. ${p.title}</h2>
            <div class="code-editor">
                <div class="problem-meta ${diffClass}" style="margin-bottom:15px;">${p.difficulty} | ${p.score} pts</div>
                <div style="margin-bottom:15px; line-height:1.6;">${p.description}</div>
                <h4 style="margin-bottom:10px;">Write your Python3 code:</h4>
                <textarea id="code" placeholder="# Enter your code here"></textarea>
                <button onclick="submitCode(${p.id})">Submit</button>
                <div id="result"></div>
            </div>
            <button onclick="enterContest(${currentContestId})">Back to Contest</button>
            `;
            document.getElementById('content').innerHTML = html;
        });
}

function submitCode(problemId) {
    const code = document.getElementById('code').value;
    const resultDiv = document.getElementById('result');
    resultDiv.innerHTML = '<div class="result result-pending">Judging...</div>';
    
    fetch('/api/submit', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
            problem_id: problemId,
            contest_id: currentContestId,
            code: code
        })
    }).then(res => res.json()).then(sub => {
        let resultClass = sub.status === 'Accepted' ? 'result-accepted' : 'result-wrong';
        resultDiv.innerHTML = `
        <div class="result ${resultClass}">
            Status: ${sub.status}<br>
            Score: ${sub.score}<br>
            Time: ${sub.run_time}ms
        </div>
        `;
    }).catch(err => {
        resultDiv.innerHTML = '<div class="result result-wrong">Error submitting code</div>';
    });
}

function showRank() {
    fetch(`/api/rank/${currentContestId}`)
        .then(res => res.json())
        .then(data => {
            const ranks = data.ranks;
            const problemIds = data.problem_ids;
            
            let html = '<h2>Rankings</h2>';
            
            if (data.is_frozen) {
                html += '<div class="freeze-banner">⚠️ Scoreboard is frozen - Last hour submissions are not shown</div>';
            }
            
            html += '<div class="rank-table"><table><thead><tr><th>Rank</th><th>User</th><th>Total Score</th><th>Total Time</th>';
            
            problemIds.forEach(pid => {
                html += `<th>Problem ${pid}</th>`;
            });
            
            html += '</tr></thead><tbody>';
            
            ranks.forEach((r, idx) => {
                html += `<tr><td>${idx + 1}</td><td>${r.username}</td><td>${r.total_score}</td><td>${r.total_time}</td>`;
                problemIds.forEach(pid => {
                    const stat = r.problem_stats[pid];
                    if (stat && stat.ac) {
                        html += `<td class="ac-cell">AC (${stat.wa} WA)</td>`;
                    } else if (stat && stat.wa > 0) {
                        html += `<td class="wa-cell">${stat.wa} WA</td>`;
                    } else {
                        html += `<td>-</td>`;
                    }
                });
                html += '</tr>';
            });
            
            html += '</tbody></table></div>';
            html += `<button onclick="enterContest(${currentContestId})">Back to Contest</button>`;
            
            document.getElementById('content').innerHTML = html;
        });
}

function showSubmissions() {
    fetch(`/api/submissions/${currentContestId}`)
        .then(res => res.json())
        .then(subs => {
            let html = '<h2>My Submissions</h2><div class="submission-history">';
            
            subs.forEach(s => {
                let resultClass = s.status === 'Accepted' ? 'result-accepted' : 'result-wrong';
                html += `
                <div class="submission-item">
                    <div>Problem ${s.problem_id} - <span class="${resultClass}">${s.status}</span></div>
                    <div>Score: ${s.score} | Time: ${s.run_time}ms</div>
                    <div>Time: ${new Date(s.submit_time).toLocaleString()}</div>
                    <details style="margin-top:10px;">
                        <summary>View Code</summary>
                        <pre style="background:#f5f5f5; padding:10px; margin-top:10px; font-family:monospace;">${s.code}</pre>
                    </details>
                </div>
                `;
            });
            
            if (subs.length === 0) {
                html += '<p>No submissions yet</p>';
            }
            
            html += `</div><button onclick="enterContest(${currentContestId})">Back to Contest</button>`;
            document.getElementById('content').innerHTML = html;
        });
}

function showCreateContest() {
    const html = `
    <h2>Create New Contest</h2>
    <div class="create-form">
        <input type="text" id="contest-title" placeholder="Contest Title">
        <input type="datetime-local" id="start-time">
        <input type="datetime-local" id="end-time">
        <label style="display:block; margin-bottom:10px;">
            <input type="checkbox" id="is-public" checked> Public Contest
        </label>
        <label>Problem IDs (comma separated):</label>
        <input type="text" id="problem-list" placeholder="e.g. 1,2,3">
        <button onclick="createContest()">Create Contest</button>
    </div>
    <button onclick="showContests()" style="margin-top:20px;">Back</button>
    `;
    document.getElementById('content').innerHTML = html;
}

function createContest() {
    const title = document.getElementById('contest-title').value;
    const startTime = document.getElementById('start-time').value;
    const endTime = document.getElementById('end-time').value;
    const isPublic = document.getElementById('is-public').checked;
    const problemList = document.getElementById('problem-list').value.split(',').map(Number);
    
    fetch('/api/contests', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
            title,
            start_time: new Date(startTime).toISOString(),
            end_time: new Date(endTime).toISOString(),
            is_public: isPublic,
            problem_list: problemList
        })
    }).then(res => res.json()).then(data => {
        alert('Contest created successfully!');
        showContests();
    }).catch(err => alert('Failed to create contest'));
}

checkAuth();
