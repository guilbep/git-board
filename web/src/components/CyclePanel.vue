<!-- The cycle on the issue page (experimental; api.md routes 49 and 50):
     the steps, the step's gate and whose turn it is, the branches, the
     pull request and the environments, and the controls the server
     offers the viewer now. v1's IssueStep and its Cycle* panels (Intent,
     Risk, Plan, Code, Review, Verify), lean: one box, each control one
     action of route 50, sent from the version read (If-Match). -->
<template>
  <section class="gb-cyc" :class="{ 'is-yours': !cycle.done && cycle.mine }" aria-label="The cycle">
    <!-- the steps are the navigation: a click shows that step's record -->
    <ol class="gb-cyc-cells" aria-label="The steps">
      <li v-for="c in steps" :key="c.id" :class="[`is-${c.state}`, { 'is-shown': c.id === shownId }]">
        <a class="gb-cyc-cell" :href="stepHref(id, c.id)" :aria-current="c.state === 'current' ? 'step' : undefined" @click="openStep($event, c.id)"><span class="gb-cyc-n">{{ c.n }}</span> {{ c.name }}</a>
        <span v-if="c.state !== 'ahead' && reason(cycle, c)" class="gb-hint gb-cyc-why">{{ reason(cycle, c) }}</span>
      </li>
    </ol>

    <div class="gb-cyc-now">
    <p class="gb-cyc-head">
      <b><template v-if="cycle.at">Step {{ steps.find((c) => c.id === cycle.at)?.n ?? cycle.step }} · </template>{{ cycle.name }}</b><template v-if="risk"> · {{ risk }} risk</template>
      <span v-if="cycle.gate" class="gb-cyc-gate"> — {{ cycle.gate }}</span>
    </p>
    <p v-if="cycle.note" class="gb-note">
      <button v-if="noteAt && noteAt !== shownId" type="button" class="gb-linkbtn" data-testid="cycle-note" @click="view(noteAt)">{{ cycle.note }}</button>
      <template v-else>{{ cycle.note }}</template>
    </p>
    <p v-if="!cycle.done" class="gb-note" data-testid="cycle-waits">{{ waits }}</p>
    <div v-if="ev.uncounted?.length" class="gb-note" role="group" aria-label="What does not count" data-testid="uncounted">
      <p>{{ ev.signed ? 'This project counts signed decisions only.' : 'A signature here is not one of what it is on.' }} Not counted:</p>
      <ul><li v-for="u in ev.uncounted" :key="u.id">{{ u.what }} by {{ u.by }}, {{ on(u.at) }}: {{ u.why }}.</li></ul>
    </div>
    </div>

    <ul v-if="lanes.length > 1" class="gb-cyc-lanes" aria-label="The issue's branches">
      <li v-for="l in lanes" :key="l.branch"><code>{{ l.branch }}</code> at {{ stepName(l.step) }}<template v-if="l.done">, merged</template><template v-else-if="l.closed">, closed</template></li>
    </ul>
    <p v-if="envs.length" class="gb-cyc-envs" aria-label="Environments">
      <span v-for="e in envs" :key="e.name" class="gb-badge">{{ e.name }}{{ e.version ? ` ${e.version}` : '' }}{{ e.in ? ': has it' : '' }}</span>
    </p>

    <!-- the step shown: what the view holds for it, read only off the issue's step -->
    <div v-if="kind" class="gb-cyc-record" role="group" :aria-label="`${shown?.name ?? ''}: the record`">
      <p v-if="!acting" class="gb-cyc-back">
        <b>{{ shown?.n }} {{ shown?.name }}</b>, read only.
        <button type="button" class="gb-linkbtn" @click="view(cycle.at)">Back to the current step</button>
      </p>
      <p v-if="closed" data-testid="cycle-not-open">{{ closed }}</p>
      <p v-if="passed" data-testid="cycle-reason">{{ passed }}</p>
      <p v-else-if="!closed && !acting && !held(cycle, kind) && !(kind === 6 && lastRev)">Nothing yet.</p>

      <template v-if="kind === 1">
        <ul v-if="checks.length && !writing" class="gb-cyc-criteria" aria-label="The acceptance criteria">
          <li v-for="k in checks" :key="k.index"><template v-if="k.by"><GbIcon name="check" small /> </template>{{ k.text }}<span v-if="k.by" class="gb-hint"> checked by {{ k.by }}</span></li>
        </ul>
        <p v-else-if="ev.no_criteria">Accepted with no criteria.</p>
        <ul v-if="ev.criteria_problems?.length" class="gb-cyc-criteria" aria-label="Where the description reads differently">
          <li v-for="p in ev.criteria_problems" :key="p" class="gb-note">{{ p }}</li>
        </ul>
        <CriteriaRows v-if="rows" :key="cycle.version ?? ''" :items="rowsNow" :busy="busy" :open="acting && !checks.length" @editing="(on) => (writing = on)" @save="(lines) => act('set-criteria', { body: lines.join('\n') })" />
        <p v-else-if="acting && cycle.actions?.includes('no-criteria')">{{ criteriaHow }}</p>
      </template>
      <p v-else-if="kind === 2 && risk">{{ cap(risk) }} risk<template v-if="riskSet">, set by {{ riskSet.by }} on {{ day(riskSet.at) }}</template>.</p>
      <template v-else-if="kind === 3">
        <h3 v-if="plan.title" class="gb-cyc-plan-title" data-testid="plan-title">{{ plan.title }}</h3>
        <p v-if="ev.plan"><code>{{ ev.plan.path }}</code> on <code>{{ ev.plan.ref }}</code><template v-if="ev.plan.status">, status {{ ev.plan.status }}</template><template v-if="ev.plan.by">, by {{ byWhom(ev.plan.by, ev.plan.agent) }}</template>.</p>
        <p v-if="planPr" data-testid="plan-pull">The plan is in pull request <a :href="safeHref(planPr.url)" target="_blank" rel="noopener noreferrer">{{ prLine(planPr) }}</a>, {{ planPr.reviews?.length || 'no' }} review{{ planPr.reviews?.length === 1 ? '' : 's' }}.</p>
        <p v-if="!ev.plan && !cycle.skipped?.includes(3)" data-testid="plan-how">There is no plan file yet. Write one in <code>{{ cycle.stages.plans }}/</code>, on a branch of this issue. Its front matter names the issue and its status: <code>issue: {{ id.slice(0, 7) }}</code> and <code>status: draft</code>.</p>
        <p v-if="ev.plan_approval">Approved by {{ byWhom(ev.plan_approval.by, ev.plan_approval.agent) }} on {{ day(ev.plan_approval.at) }}.<template v-if="ev.plan_approval.solo"> Nobody else reviewed it: the project has one person.</template></p>
        <template v-if="ev.plan_return">
          <p data-testid="plan-return">Sent back by {{ byWhom(ev.plan_return.by, ev.plan_return.agent) }} on {{ day(ev.plan_return.at) }}.<template v-if="returnMoved(cycle) !== null"> {{ returnMoved(cycle) ? 'The branch has new commits since.' : 'Nothing was committed since.' }}</template></p>
          <blockquote class="gb-cyc-quote">{{ ev.plan_return.body }}</blockquote>
        </template>
        <form v-if="planText" class="gb-cyc-form" aria-label="Edit the plan" @submit.prevent="savePlan">
          <MarkdownEditor v-model="planText.text" class="gb-cyc-wide" label="The plan" :disabled="busy" @submit="savePlan" />
          <div class="gb-cyc-actions">
            <button type="submit" class="gb-btn gb-btn-primary gb-btn-sm" :disabled="busy || !planText.text.trim()">{{ busy ? 'Saving…' : 'Save the plan' }}</button>
            <button type="button" class="gb-btn gb-btn-sm" :disabled="busy" @click="planText = null">Cancel</button>
            <span class="gb-hint">One commit of yours on {{ planText.branch }}. Its status stays.</span>
          </div>
        </form>
        <div v-else-if="acting && cycle.step === 3 && ev.plan && !ev.plan_approval && sees && !me?.login" class="gb-cyc-actions">
          <button type="button" class="gb-btn gb-btn-sm" :disabled="busy" @click="openPlan">Edit the plan</button>
        </div>
        <details v-if="plan.html && !planText" class="gb-cyc-plan-box" :open="plan.html.length < 2000">
          <summary>Read the plan</summary>
          <div class="gb-cyc-plan" v-html="plan.html" />
        </details>
      </template>
      <template v-else-if="kind === 4">
        <ul v-if="ev.tests?.length" class="gb-cyc-criteria" aria-label="The test files">
          <li v-for="t in ev.tests" :key="t.path"><code>{{ t.path }}</code><template v-if="t.commit"> in <code>{{ short(t.commit) }}</code></template></li>
        </ul>
        <p>{{ testRule(cycle) }}</p>
      </template>
      <ul v-else-if="kind === 5 && commits.length" class="gb-cyc-commits" aria-label="The branch's commits">
        <li v-for="k in commits" :key="k.sha">
          <button type="button" class="gb-linkbtn gb-mono" :aria-expanded="shownCommit === k.sha" :aria-label="`The changes of ${short(k.sha)}: ${k.subject}`" @click="shownCommit = shownCommit === k.sha ? '' : k.sha">{{ short(k.sha) }}</button> {{ k.subject }}<span v-if="k.agent" class="gb-hint"> by the {{ agentName(k.agent) }}</span>
          <span class="gb-cyc-lines"><span aria-hidden="true">+{{ k.added }} −{{ k.removed }}</span><span class="visually-hidden">{{ linesLabel(k.added, k.removed) }}</span></span>
          <ChangesView v-if="shownCommit === k.sha" :id="id" :commit="k.sha" :events="events" :threads="cycle.threads" :say="say" class="gb-cyc-diff" />
        </li>
      </ul>
      <ul v-else-if="kind === 6 && pr?.reviews?.length" class="gb-cyc-criteria" aria-label="The reviews">
        <li v-for="r in pr.reviews" :key="r.login + r.commit">{{ r.login }}: {{ r.state.toLowerCase().replace('_', ' ') }} at <code>{{ short(r.commit) }}</code></li>
      </ul>
      <ul v-else-if="kind === 7 && (signoffs.length || ev.runs?.length)" class="gb-cyc-criteria" aria-label="The sign-offs and runs">
        <li v-for="r in ev.runs ?? []" :key="'run' + r.at">Run by {{ byWhom(r.by, r.agent) }}<template v-if="r.commit"> at <code>{{ short(r.commit) }}</code></template> on {{ day(r.at) }}</li>
        <li v-for="o in signoffs" :key="'so' + o.at">{{ o.status }} signed off by {{ byWhom(o.by, o.agent) }} on {{ day(o.at) }}<template v-if="o.why">: {{ o.why }}</template></li>
      </ul>
      <SecurityStep v-if="kind === SECURITY" :cycle="cycle" :acting="acting" :busy="busy" :act="act" :error="error" @show="showFinding" />
      <!-- the change to review: the branch's files, each file's diff on a click -->
      <p v-if="kind === 6 && open.length" data-testid="cycle-threads">
        {{ open.length }} open comment{{ open.length === 1 ? '' : 's' }} on lines:
        <template v-for="(t, i) in open" :key="t.id"><template v-if="i">, </template><button type="button" class="gb-linkbtn gb-mono" @click="showLine(t.path, t.line, t.side)">{{ t.path }}:{{ t.head_line || t.line }}</button><template v-if="t.changed"> (the line changed since)</template></template>.
      </p>
      <ChangesView v-if="(kind === 6 || kind === SECURITY) && ev.head" :id="id" :focus="focus" :picks="picks" :events="events" :threads="cycle.threads" :say="say" class="gb-cyc-diff" />
      <!-- the last verdict on the whole change, and what moved since -->
      <template v-if="kind === 6 && lastRev">
        <p data-testid="cycle-last-review">{{ reviewLine(lastRev, day(lastRev.at)) }}</p>
        <p v-if="independence(cycle, lastRev)" class="gb-hint" data-testid="cycle-independence">{{ independence(cycle, lastRev) }}</p>
        <blockquote v-if="lastRev.body" class="gb-cyc-quote">{{ lastRev.body }}</blockquote>
        <p v-if="acting && lastRev.state === 'APPROVE' && lastRev.after === 0 && pr?.state === 'OPEN' && pr.can_merge && mergeMain && !cycle.security_left" data-testid="cycle-next">Next: merge #{{ pr.number }}. Verify comes after the merge.</p>
      </template>
    </div>

    <!-- the base's checks at the head (ADR 0001), and the run of those not proven -->
    <template v-if="(proof.length || suites.length || red) && kind !== 7 && (acting || kind === 5 || kind === 6)">
      <TestRuns :key="id" :proof="proof" :suites="suites" :red="red" :head="ev.head ?? ''" :acting="acting" :running="running" @run="runChecks" />
      <p v-if="runNote" class="gb-note" data-testid="run-note">{{ runNote }}</p>
    </template>

    <p v-if="acting && cycle.no_checks" class="gb-note" data-testid="no-checks">
      <template v-if="cycle.no_checks === 'none'">This project has no check, so nothing can be proven here. <a href="#/settings/cycle">Set up the cycle</a></template>
      <template v-else>The checks of .git-board.toml are not on the base branch yet: they count from there. <a href="#/settings/cycle">See the set-up</a></template>
    </p>
    <p v-if="acting && cycle.actions?.includes('ready-for-review')" data-testid="cycle-code-how">
      When the work is done, mark it ready for review: the status moves to {{ cycle.stages.in_review?.[0] ?? 'in-review' }} once the checks pass at the branch's head. A pull request is optional until then. Review merges the branch through it.
    </p>

    <!-- the base moved: Update the branch merges it in, a person resolves what git cannot -->
    <div v-if="acting && updatable" class="gb-cyc-update" role="group" aria-label="Update the branch">
      <p data-testid="cycle-update">{{ ev.base }} moved since {{ ev.branch }} started from it. Update the branch merges {{ ev.base }} into it on this machine, then pushes it. The checks at the new head then wait for a run.</p>
      <div class="gb-cyc-actions">
        <button type="button" class="gb-btn gb-btn-primary gb-btn-sm" :disabled="busy" @click="act('update-branch')">{{ busy ? 'Updating…' : 'Update the branch' }}</button>
      </div>
    </div>
    <!-- the plan not marked delivered: one commit on the issue's branch, so it goes in the work's pull request -->
    <div v-if="acting && planToDeliver(cycle)" class="gb-cyc-update" role="group" aria-label="Mark the plan delivered">
      <p data-testid="cycle-plan-deliver">The plan is not marked delivered. Mark the plan delivered writes <code>status: delivered</code> in <code>{{ ev.plan?.path }}</code> on <code>{{ ev.branch }}</code>, as one commit on this machine. Push the branch then sends it with the pull request, and the checks at the new head wait for a run.</p>
      <div class="gb-cyc-actions">
        <button type="button" class="gb-btn gb-btn-sm" :disabled="busy" @click="act('deliver-plan')">Mark the plan delivered</button>
      </div>
    </div>
    <!-- commits here that origin lacks: a plain push, never forced -->
    <div v-if="acting && (cycle.ahead ?? 0) > 0" class="gb-cyc-actions" role="group" aria-label="Push the branch">
      <span data-testid="cycle-ahead">{{ cycle.ahead }} commit{{ cycle.ahead === 1 ? '' : 's' }} here {{ cycle.ahead === 1 ? 'is' : 'are' }} not on origin yet.</span>
      <button type="button" class="gb-btn gb-btn-sm" :disabled="busy" @click="act('push-branch')">Push the branch</button>
    </div>
    <div v-if="conflicts.length" class="gb-note" role="group" aria-label="The files in conflict">
      <ul class="gb-cyc-criteria">
        <li v-for="f in conflicts" :key="f"><code>{{ f }}</code></li>
      </ul>
    </div>

    <!-- the pull request (the forge's gate), or the button opening one -->
    <div v-if="pr && (acting || kind >= 5)" class="gb-cyc-pr" role="group" aria-label="Pull request">
      <a :href="safeHref(pr.url)" target="_blank" rel="noopener noreferrer">{{ prLine(pr) }}</a> {{ pr.title }}
      <ul v-if="pr.checks.length" class="gb-cyc-checks">
        <li v-for="ch in pr.checks" :key="ch.name" :class="`is-${ch.state}`"><a v-if="ch.url" :href="safeHref(ch.url)" target="_blank" rel="noopener noreferrer">{{ ch.name }}</a><template v-else>{{ ch.name }}</template>: {{ ch.state }}<template v-if="ch.required"> (required)</template></li>
      </ul>
      <p v-if="pr.waits.length" class="gb-note">Waits for {{ pr.waits.join(', ') }}.</p>
      <!-- a failed check, in words above Merge: its run, and the run again -->
      <div v-for="ch in acting ? redChecks : []" :key="'red' + ch.name" class="gb-cyc-actions" role="group" :aria-label="`The check ${ch.name} failed`">
        <span data-testid="cycle-red">The check {{ ch.name }} failed on {{ forgeName(pr.url) }}.<template v-if="pr.can_merge"> The forge allows the merge all the same.</template></span>
        <a v-if="ch.url" class="gb-btn gb-btn-sm" :href="safeHref(ch.url)" target="_blank" rel="noopener noreferrer">Open the run</a>
        <button v-if="ch.url && !atForge" type="button" class="gb-btn gb-btn-primary gb-btn-sm" :disabled="busy" @click="act('rerun-check', { number: pr.number, check: ch.name })">Run it again</button>
      </div>
      <div v-if="acting" class="gb-cyc-actions">
        <a v-if="pr.state === 'OPEN' && atForge" class="gb-btn gb-btn-sm" :href="safeHref(pr.url)" target="_blank" rel="noopener noreferrer">Merge #{{ pr.number }} on {{ forgeName(pr.url) }}</a>
        <button v-if="pr.state === 'OPEN' && !atForge" type="button" class="gb-btn gb-btn-sm" :class="mergeMain ? 'gb-btn-primary' : ''" :disabled="busy || !pr.can_merge || !!cycle.security_left" @click="act('merge', { number: pr.number, sha: pr.head })">Merge #{{ pr.number }}</button>
        <button v-if="pr.state === 'OPEN' && !atForge" type="button" class="gb-btn gb-btn-sm" :aria-expanded="editing" :disabled="busy" @click="startEdit">Edit</button>
        <button type="button" class="gb-linkbtn" :disabled="busy" @click="act('refresh')">Check again</button>
        <span v-if="pr.state === 'OPEN' && cycle.security_left" class="gb-hint" data-testid="merge-security">The merge waits for the security step: {{ cycle.security_left }}.</span>
        <span v-if="pr.state === 'OPEN' && hereOnly" class="gb-hint" data-testid="merge-here">Others can merge without seeing this.</span>
        <span v-if="cycle.pr_checked_at" class="gb-hint">read {{ new Date(cycle.pr_checked_at).toLocaleTimeString() }}</span>
      </div>
      <form v-if="acting && editing" class="gb-cyc-form" @submit.prevent="act('edit-pull', { number: pr.number, title: prTitle, body: prBody }).then((ok) => ok && (editing = false))">
        <input v-model="prTitle" class="gb-input" aria-label="The pull request's title" />
        <textarea v-model="prBody" class="gb-input" rows="3" aria-label="The pull request's description" />
        <button type="submit" class="gb-btn gb-btn-primary gb-btn-sm" :disabled="busy || !prTitle.trim()">Save</button>
      </form>
    </div>
    <div v-else-if="acting && !atForge && ev.branch && cycle.step >= 4" class="gb-cyc-actions">
      <button type="button" class="gb-btn gb-btn-sm" :disabled="busy || cycle.pushed === false" @click="act('open-pull', { branch: ev.branch })">Open a pull request from {{ ev.branch }}</button>
      <span v-if="cycle.pushed === false" class="gb-hint" data-testid="cycle-unpushed">The branch is not on origin yet: push it to open a pull request.</span>
    </div>

    <template v-for="c in acting && !planText ? shownControls : []" :key="c.kind === 'press' ? c.action : c.kind">
      <div v-if="c.kind === 'press'" class="gb-cyc-actions">
        <button type="button" class="gb-btn gb-btn-sm" :class="c.action === 'no-criteria' || updatable ? '' : 'gb-btn-primary'" :disabled="busy" @click="act(c.action)">{{ c.label }}</button>
      </div>
      <!-- each class says what it changes; the one picked shows before it is set -->
      <form v-else-if="c.kind === 'risk'" class="gb-cyc-form" @submit.prevent="act('set-risk', { risk: picked })">
        <fieldset class="gb-cyc-risks" :disabled="busy">
          <legend>The risk class</legend>
          <label v-for="k in RISKS" :key="k">
            <input v-model="picked" type="radio" :name="`gb-risk-${id}`" :value="k" :aria-label="cap(k)" :aria-describedby="`gb-risk-${id}-${k}`" />
            <span><b>{{ cap(k) }}</b><span :id="`gb-risk-${id}-${k}`" class="gb-hint gb-cyc-how">{{ riskLine(cycle, k) }}</span></span>
          </label>
        </fieldset>
        <button type="submit" class="gb-btn gb-btn-primary gb-btn-sm" :disabled="busy || !picked">{{ picked ? `Set the risk: ${picked}` : 'Set the risk' }}</button>
      </form>
      <div v-else-if="c.kind === 'return'" class="gb-cyc-form">
        <button type="button" class="gb-btn gb-btn-sm" :aria-expanded="returning" :disabled="busy" @click="returning = !returning">Send back with a comment</button>
        <form v-if="returning" class="gb-cyc-form" aria-label="Send the plan back" @submit.prevent="act('return-plan', { body: text.trim() }).then((ok) => ok && (returning = false))">
          <textarea v-model="text" class="gb-input" rows="2" aria-label="What to change in the plan" required />
          <button type="submit" class="gb-btn gb-btn-primary gb-btn-sm" :disabled="busy || !text.trim()">Send back</button>
        </form>
      </div>
      <form v-else-if="c.kind === 'verdict'" class="gb-cyc-form" @submit.prevent>
        <textarea v-model="text" class="gb-input" rows="2" aria-label="Your comment on the description" placeholder="Which changes? (optional to approve)" />
        <div class="gb-cyc-actions">
          <button type="button" class="gb-btn gb-btn-primary gb-btn-sm" :disabled="busy" @click="verdict('approve')">Approve v{{ cycle.body_version ?? 1 }}</button>
          <button type="button" class="gb-btn gb-btn-sm" :disabled="busy || !text.trim()" @click="verdict('request-changes')">Request changes</button>
        </div>
      </form>
      <form v-else-if="c.kind === 'review'" class="gb-cyc-form" aria-label="Review" @submit.prevent="review">
        <p v-if="lastRev">Review again: your verdict replaces the last one.</p>
        <p class="gb-hint" data-testid="review-records">An approval records your name, your line and the commit it reads{{ ev.head ? ` (${short(ev.head)})` : '' }}, as a comment on this issue. The sync takes it to the pull request.</p>
        <textarea v-model="text" class="gb-input" rows="2" aria-label="Your review" placeholder="Explain the change in one line to approve it, or say what to change" />
        <div class="gb-cyc-actions">
          <select v-model="reviewState" class="gb-input gb-cyc-select" aria-label="Your verdict">
            <option value="APPROVE">Approve</option>
            <option value="REQUEST_CHANGES">Request changes</option>
            <option value="COMMENT">Comment</option>
          </select>
          <button type="submit" class="gb-btn gb-btn-sm" :class="approvedNext ? '' : 'gb-btn-primary'" :disabled="busy || !text.trim()">{{ lastRev ? 'Submit a new review' : 'Submit the review' }}</button>
        </div>
      </form>
      <!-- Verify, one screen: the question, what is left, the checks, the criteria, one sign-off -->
      <div v-else-if="c.kind === 'verify'" class="gb-cyc-verify">
        <h3 class="gb-cyc-q">Is this issue done?</h3>
        <p data-testid="verify-answer" :class="left.length ? '' : 'gb-cyc-yes'">
          <template v-if="left.length">Not yet. Left to do: <b>{{ left.join(', then ') }}.</b></template>
          <template v-else><GbIcon name="check" small /> Yes. You can sign off.</template>
        </p>
        <!-- the plan's status is a warning, never a block (ADR 0001, section 11) -->
        <p v-if="ev.plan && ev.plan.status !== 'delivered'" class="gb-hint" data-testid="verify-plan">
          The plan is not marked delivered. The sign-off does not wait for it. To mark it, set <code>status: delivered</code> in <code>{{ ev.plan.path }}</code> through a pull request to {{ (ev.base ?? '').replace(/^origin\//, '') }}.
        </p>

        <div class="gb-cyc-box" role="group" aria-label="The checks">
          <b>1. The checks<template v-if="proof.length"> on the merged code</template></b>
          <!-- merged on a base that declares checks: their signed results at the merged commit -->
          <template v-if="proof.length">
            <ul v-if="namedProof.length" class="gb-cyc-checks">
              <li v-for="k in namedProof" :key="k.name" :class="k.verdict === 'FAILED' ? 'is-failure' : ''"><RunVerdict :check="k" :open="shownLog === k.result?.log" @toggle="showLog" /></li>
            </ul>
            <RunLog :name="shownLog" />
            <p v-if="!unprovenNames.length">Proven at the merged commit <code>{{ short(mergedAt) }}</code>. Nothing to paste.</p>
            <template v-else>
              <p data-testid="verify-unproven">No signed result at the merged commit <code>{{ short(mergedAt) }}</code><template v-if="proofWhy">: {{ proofWhy }}</template>. A run on the branch does not count, because the merge made a new commit.</p>
              <div class="gb-cyc-actions">
                <button type="button" class="gb-btn gb-btn-primary gb-btn-sm" :disabled="running" data-testid="run-checks" @click="runChecks()">{{ running ? 'Running…' : 'Run the checks now' }}</button>
                <span class="gb-hint">On this machine, at <code>{{ short(mergedAt) }}</code>. Each result is signed and sent to origin.</span>
              </div>
            </template>
            <p v-if="runNote" class="gb-note" data-testid="run-note">{{ runNote }}</p>
          </template>
          <!-- no check declared there: a pasted run is the record -->
          <template v-else>
            <p v-if="ran"><GbIcon name="check" small /> A run is recorded{{ ev.head ? ` at ${short(ev.head)}` : '' }}.</p>
            <form class="gb-cyc-form" @submit.prevent="run">
              <textarea v-model="output" class="gb-input gb-mono" rows="3" aria-label="A run's output" :placeholder="`Paste a run's output${ev.head ? ` at ${short(ev.head)}` : ''}`" />
              <button type="submit" class="gb-btn gb-btn-sm" :disabled="busy || !output.trim()">Record the run</button>
            </form>
          </template>
        </div>

        <!-- a criterion a proven test proves needs no look: its own group, with the test and its verdict -->
        <div v-if="forYou.length" class="gb-cyc-box" role="group" :aria-label="marked ? 'For you to look at' : 'Acceptance criteria'">
          <b>2. {{ marked ? 'For you to look at' : 'The acceptance criteria' }} · {{ forYou.length - unchecked }} of {{ forYou.length }}</b>
          <ul class="gb-cyc-ticks">
            <li v-for="k in forYou" :key="k.index">
              <label>
                <input type="checkbox" :checked="!!k.by" :disabled="!!k.by || busy" @change="act('check', { index: k.index })" />
                <span>{{ k.text }}<span v-if="k.by" class="gb-hint"> checked by {{ k.by }}</span>
                  <span v-if="k.how" class="gb-hint gb-cyc-how">How to test: {{ k.how }}</span>
                  <span v-if="k.provedBy" class="gb-hint gb-cyc-how gb-mono">{{ k.provedBy }}: {{ k.verdict ?? 'not run' }}</span>
                </span>
              </label>
              <!-- a declared check or suite not proven: run it here, where the sign-off reads -->
              <button v-if="k.provedBy && k.verdict && k.verdict !== 'not declared' && !k.verdict.startsWith('not read')" type="button" class="gb-linkbtn gb-cyc-run" :disabled="running" @click="runChecks([k.provedBy])">{{ running ? 'A run is busy' : `Run ${k.provedBy}` }}</button>
            </li>
          </ul>
        </div>
        <div v-if="proved.length" class="gb-cyc-box" role="group" aria-label="Proved by a test">
          <b>Proved by a test · {{ proved.length }} of {{ marked }} · nothing to do</b>
          <ul class="gb-cyc-ticks">
            <li v-for="k in proved" :key="k.index" class="gb-cyc-proved">
              <GbIcon name="check" small />
              <span>{{ k.text }}<span class="gb-hint gb-cyc-how gb-mono">{{ k.provedBy }} · {{ k.verdict }}</span></span>
            </li>
          </ul>
        </div>

        <form class="gb-cyc-form gb-cyc-signoff" @submit.prevent="act('signoff', left.length && why.trim() ? { why: why.trim() } : {})">
          <!-- the server asks for the proofs and every criterion checked, or a reason -->
          <input v-if="left.length && anyway" v-model="why" class="gb-input" aria-label="Why sign off all the same" placeholder="The reason is kept on the issue" />
          <p v-if="left.length && anyway && cycle.security_left" class="gb-hint">The reason goes to the board: do not describe the finding.</p>
          <div class="gb-cyc-actions">
            <button type="submit" class="gb-btn gb-btn-primary gb-btn-sm" :disabled="busy || (left.length > 0 && !why.trim())">Sign off {{ ev.status }}</button>
            <button v-if="left.length && !anyway" type="button" class="gb-linkbtn" @click="anyway = true">Sign off anyway, and say why</button>
            <button v-if="cycle.stages.in_progress[0]" type="button" class="gb-btn gb-btn-sm" :aria-expanded="backing" :disabled="busy" @click="backing = !backing">Send back to {{ cycle.stages.in_progress[0] }}</button>
          </div>
        </form>
        <!-- not done: the way back, with what is missing kept on the issue -->
        <form v-if="backing" class="gb-cyc-form" aria-label="Send the issue back" @submit.prevent="act('send-back', { body: missing.trim() })">
          <textarea v-model="missing" class="gb-input" rows="2" aria-label="What is missing" placeholder="The comment is kept on the issue" required />
          <button type="submit" class="gb-btn gb-btn-primary gb-btn-sm" :disabled="busy || !missing.trim()">Send back</button>
        </form>
      </div>
    </template>

    <p v-if="error" class="gb-save-error" role="alert">
      <GbIcon name="error" small /> {{ error }}
      <button v-if="stale" type="button" class="gb-stale-btn" @click="emit('reload')">Reload</button>
    </p>
  </section>
</template>

<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue';
import { cycleAct, getCycle, getPlan, isStale, message, enc, send, type PlanText } from '@/api';
import { checksEvent, proofAt, proofChecks, redRun, suiteChecks, unproven } from '@/checksrun';
import { onLive } from '@/live';
import type { Cycle, CycleActBody } from '@/api/cycletypes';
import type { IssueEvent } from '@/api/types';
import { me, on, sees, sets } from '@/me';
import { RISKS, agentName, byWhom, cells, controls, criteria, criteriaHow as criteriaHowOf, failed, forgeName, held, independence, kindAt, lastReview, reviewLine, needsUpdate, noteStep, notOpen, planParts, planPull, planToDeliver, prLine, ranAtHead, reason, returnMoved, riskBy, riskLine, short, stepHref, testRule, verifyLeft } from '@/cycleact';
import { SECURITY, STEPS, kindOf, linesLabel, listOf } from '@/cycle';
import { safeHref } from '@/links';
import { openThreads, ranges, type Say } from '@/review';
import GbIcon from '@/components/GbIcon.vue';
import MarkdownEditor from '@/components/MarkdownEditor.vue';
import CriteriaRows from '@/components/CriteriaRows.vue';
import RunLog from '@/components/RunLog.vue';
import RunVerdict from '@/components/RunVerdict.vue';
import TestRuns from '@/components/TestRuns.vue';
import SecurityStep from '@/components/SecurityStep.vue';
import ChangesView from '@/components/ChangesView.vue';

// step: the step the page's address names (?step=), '' for the issue's own
const props = defineProps<{ id: string; cycle: Cycle; events?: IssueEvent[]; step?: string }>();
const emit = defineEmits<{ changed: [cycle: Cycle]; reload: []; step: [id: string] }>();

const ev = computed(() => props.cycle.evidence);
const steps = computed(() => cells(props.cycle));
const shownControls = computed(() => controls(props.cycle));
const checks = computed(() => criteria(props.cycle));
const risk = computed(() => props.cycle.risk ?? ev.value.risk);
const lanes = computed(() => ev.value.lanes ?? []);
const commits = computed(() => ev.value.commits ?? []);
const pr = computed(() => ev.value.pr ?? null);
const envs = computed(() => props.cycle.environments ?? []);
// the step shown below the bar: the issue's own unless another is picked.
// Only the issue's own step offers its actions.
const known = (id = '') => (id !== props.cycle.at && steps.value.some((c) => c.id === id) ? id : '');
const viewing = ref(known(props.step));
watch([() => props.id, () => props.cycle.at], () => view(''));
watch(() => props.step, (s) => (viewing.value = known(s)));
const shownId = computed(() => viewing.value || props.cycle.at);
const shown = computed(() => steps.value.find((c) => c.id === shownId.value));
// where people log in, a pull request is the forge's: it says who may
const atForge = computed(() => !!me.value?.login);
const acting = computed(() => shownId.value === props.cycle.at);
const kind = computed(() => kindAt(props.cycle, shownId.value));
const passed = computed(() => (shown.value ? reason(props.cycle, shown.value) : ''));
function view(id: string) {
  viewing.value = known(id);
  if (viewing.value !== (props.step ?? '')) emit('step', viewing.value); // the address follows
}
// a plain click shows the step here; any other (middle, Ctrl, Shift) is the browser's, on the link
function openStep(e: MouseEvent, id: string) {
  if (e.button || e.ctrlKey || e.metaKey || e.shiftKey || e.altKey) return;
  e.preventDefault();
  view(id);
}
const hereOnly = computed(() => !!ev.value.security?.findings?.some((f) => f.only_here && !f.shared));
const closed = computed(() => (shown.value ? notOpen(props.cycle, shown.value, waits.value) : ''));
const plan = computed(() => planParts(ev.value.plan?.html));
const planPr = computed(() => planPull(props.cycle));
// the commit of the Code record whose changes show, '' for none
const shownCommit = ref('');
// a line comment's file and line, from the conversation: the Review record opens on it
const focus = ref<{ path: string; line: string } | null>(null);
function showLine(path: string, line: number, side: 'old' | 'new' = 'new') {
  const review = listOf(props.cycle.stages).find((s) => kindOf(s) === 6);
  if (review) view(review.id);
  // the line as the branch has it now
  const now = props.cycle.threads?.find((t) => t.path === path && t.line === line && t.side === side)?.head_line;
  focus.value = { path, line: `${side}:${now || line}` };
}
// a finding's file: its line, in the changes below the findings
function showFinding(path: string, line: number) {
  focus.value = { path, line: `new:${line}` };
}
const picks = computed(() => ranges(props.cycle.reviews ?? [], ev.value.commits ?? [], ev.value.head, ev.value.security?.looks));
const open = computed(() => openThreads(props.cycle.threads));
defineExpose({ showLine });
const noteAt = computed(() => noteStep(props.cycle));
const riskSet = computed(() => riskBy(props.events, risk.value));
const signoffs = computed(() => {
  const status = listOf(props.cycle.stages).find((s) => s.id === shownId.value)?.status;
  return (ev.value.signoffs ?? []).filter((o) => !status || o.status === status);
});
// the criteria as rows, until the plan: after it they change in the
// description, as any other text of a work that began
const rows = computed(() => sets.value && props.cycle.step <= 3 && !props.cycle.done && !!props.cycle.stages.criteria?.length);
const rowsNow = computed(() => (ev.value.criteria ?? []).map((text, i) => {
  const m = ev.value.criteria_marks?.[i] ?? {};
  return `${text}${m.how ? ` (how: ${m.how})` : ''}${m.proved_by ? ` (proved by: ${m.proved_by})` : ''}`;
}));
const criteriaHow = computed(() => criteriaHowOf(props.cycle));
const day = (at: string) => new Date(at).toLocaleString();
const cap = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);
const stepName = (n: number) => STEPS[n] ?? '';
const waits = computed(() => {
  const w = props.cycle.waits;
  const who = w.anyone ? 'Anyone' : props.cycle.mine ? 'You' : w.login;
  return `${who} to ${w.what}.`;
});

// the plan's Markdown, while a person edits it
const planText = ref<PlanText | null>(null);
watch(() => props.id, () => (planText.value = null));
async function openPlan() {
  error.value = '';
  try {
    planText.value = await getPlan(props.id);
  } catch (e) {
    error.value = message(e);
  }
}
async function savePlan() {
  const p = planText.value;
  if (p && (await act('edit-plan', { body: p.text, commit: p.commit }))) planText.value = null;
}

const writing = ref(false); // the criteria's rows are open: they stand for the list
const busy = ref(false);
const error = ref('');
const stale = ref(false);
const text = ref('');
const output = ref('');
const why = ref('');
// Verify's criteria: those a proven test proves, the rest for a person, and how many name a test
const proved = computed(() => checks.value.filter((k) => k.proven));
const forYou = computed(() => checks.value.filter((k) => !k.proven));
const marked = computed(() => checks.value.filter((k) => k.provedBy).length);
const unchecked = computed(() => forYou.value.filter((k) => !k.by).length);
// Verify: what is left before the sign-off needs no reason; anyway opens the reason's field
const left = computed(() => verifyLeft(props.cycle));
const ran = computed(() => ranAtHead(props.cycle));
const anyway = ref(false);
const reviewState = ref<'APPROVE' | 'REQUEST_CHANGES' | 'COMMENT'>('APPROVE');
const editing = ref(false);
const returning = ref(false);
const picked = ref(''); // the risk class picked, not set yet
const backing = ref(false);
const missing = ref('');
const prTitle = ref('');
const prBody = ref('');
// the base moved past the branch: Update the branch is the main action, Merge is not
const updatable = computed(() => needsUpdate(props.cycle));
const redChecks = computed(() => failed(pr.value));
const mergeMain = computed(() => !updatable.value && !redChecks.value.length);
// the last verdict on the whole change; after an approval at the head, Merge is next
const lastRev = computed(() => lastReview(props.cycle, props.events));
const approvedNext = computed(() => lastRev.value?.state === 'APPROVE' && lastRev.value.after === 0 && !!pr.value?.can_merge && mergeMain.value);
// the files git could not merge alone, from the last Update the branch
const conflicts = ref<string[]>([]);

// act sends one action from the version read; the cycle after it comes
// back, and the issue reloads (its comments, its status)
async function act(action: string, body: CycleActBody = {}, keep = false): Promise<boolean> {
  busy.value = true;
  error.value = '';
  stale.value = false;
  conflicts.value = [];
  try {
    const c = await cycleAct(props.id, action, props.cycle.version, body);
    if (!keep) text.value = output.value = why.value = '';
    emit('changed', c);
    return true;
  } catch (e) {
    stale.value = isStale(e);
    error.value = stale.value ? 'This issue changed meanwhile: nothing was written.' : message(e);
    // a conflict: the reason, then one file a line (app/cycleupdate.go)
    if (action === 'update-branch' && message(e).includes("need a person's hands")) {
      const [head = '', ...files] = message(e).split('\n');
      error.value = head;
      conflicts.value = files.filter((f) => f.trim());
    }
    // a refusal says the page is behind: read the cycle again, so the panel and the message agree
    const id = props.id;
    void getCycle(id).then((c) => id === props.id && emit('changed', c), () => {});
    return false;
  } finally {
    busy.value = false;
  }
}

const verdict = (v: 'approve' | 'request-changes') => act('spec-verdict', { verdict: v, on: `body@v${props.cycle.body_version ?? 1}`, body: text.value.trim() });
const review = () => act('review', { state: reviewState.value, body: text.value.trim() });
// a line comment leaves the review being written as it is
const say: Say = (action, body) => act(action, body, true);
const run = () => act('verify', { output: output.value });

// the checks' run: started on the server, which answers at once; each
// check's end comes as a live event, and the cycle is read again (a proof
// note moves no issue version). Listened to from the click to the run's end.
const proof = computed(() => proofChecks(props.cycle));
const unprovenNames = computed(() => unproven(props.cycle));
// at Verify: the checks with a name (a gate that can't be read has one with none), the commit, and why not
const namedProof = computed(() => proof.value.filter((k) => k.name));
const mergedAt = computed(() => proofAt(props.cycle));
const proofWhy = computed(() => (props.cycle as { proof?: { reason?: string } }).proof?.reason ?? '');
const running = ref(false);
let stopListening: (() => void) | null = null;
function endRun() {
  stopListening?.();
  stopListening = null;
  running.value = false;
}
onUnmounted(endRun);
const suites = computed(() => suiteChecks(props.cycle));
// what a run printed, at Verify
const shownLog = ref('');
const showLog = (log: string) => (shownLog.value = shownLog.value === log ? '' : log);
const red = computed(() => redRun(props.cycle));
// the run's note on its proofs: "proofs not pushed: ..." (app ChecksRun.Pushed)
const runNote = ref('');
async function runChecks(names: string[] = [], before = false) {
  running.value = true;
  error.value = '';
  runNote.value = '';
  stopListening = onLive(
    (e) => {
      const k = checksEvent(e, props.id);
      if (!k) return;
      void getCycle(props.id).then((c) => emit('changed', c), () => {});
      if (k === 'done') {
        endRun();
        const why = (e as { error?: string }).error;
        if (why) error.value = why;
        runNote.value = (e as { step?: { line?: string } }).step?.line ?? '';
      }
    },
    { own: true },
  );
  try {
    await send('POST', `/api/issues/${enc(props.id)}/tests/run`, { body: { ...(names.length ? { names } : {}), ...(before ? { red: true } : {}) } });
  } catch (e) {
    endRun();
    error.value = message(e);
  }
}
function startEdit() {
  editing.value = !editing.value;
  prTitle.value = pr.value?.title ?? '';
  prBody.value = pr.value?.body ?? '';
}
</script>

<style scoped>
.gb-cyc { display: grid; margin: 0 0 var(--space-4); border-radius: var(--radius); gap: .875rem; margin-top: 1rem; padding: 0; border: 0; font-size: .9375rem; }
.gb-cyc p { margin: 0; }
.gb-cyc-now { display: grid; gap: .25rem; padding: 1rem 1.125rem; border-radius: 14px; background: var(--panel); }
.gb-cyc-cells { display: flex; flex-wrap: wrap; margin: 0; padding: 0; list-style: none; gap: .25rem; }
.gb-cyc-cell { font: inherit; text-decoration: none; cursor: pointer; display: grid; align-content: center; min-height: 3.25rem; padding: .375rem .75rem; border: 0; border-radius: 0; background: var(--panel); color: var(--dim); font-size: .9375rem; font-weight: 700; line-height: 1.25; }
.gb-cyc-cells .is-done .gb-cyc-cell { background: var(--cool-bg); color: var(--ink); }
.gb-cyc-cells .is-current .gb-cyc-cell { font-weight: var(--w-bold); border-color: var(--ink); background: var(--cool); color: var(--on-cool); }
.gb-cyc-cells .is-skipped .gb-cyc-cell { text-decoration: line-through; }
.gb-cyc-cells .is-shown .gb-cyc-cell { box-shadow: inset 0 -.1875rem 0 var(--ink); }
.gb-cyc-why { margin-left: var(--space-1); }
.gb-cyc-record { display: grid; gap: .75rem; padding-top: 0; border: 0; }
.gb-cyc-plan-title { margin: 0; font-size: inherit; }
.gb-cyc-risks { display: grid; gap: var(--space-2); min-width: 0; margin: 0; padding: 0; border: 0; }
.gb-cyc-risks legend { padding: 0; }
.gb-cyc-risks label { display: flex; align-items: flex-start; gap: var(--space-2); cursor: pointer; }
.gb-cyc-form .gb-cyc-risks input { flex: none; width: 1.25rem; height: 1.25rem; margin: 0; accent-color: var(--cool); }
.gb-cyc-plan-box summary { cursor: pointer; }
.gb-cyc-quote { margin: 0; padding-left: var(--space-2); border-left: var(--border-w) solid var(--line); white-space: pre-wrap; }
.gb-cyc-n { font-variant-numeric: tabular-nums; }
.gb-cyc-gate { color: var(--dim); }
.gb-cyc-lanes, .gb-cyc-checks, .gb-cyc-criteria { margin: 0; padding-left: 1.25rem; }
.gb-cyc-commits { margin: 0; padding-left: 1.25rem; }
.gb-cyc-diff { margin-top: var(--space-2); }
.gb-cyc-lines { margin-left: .25rem; color: var(--dim); font-variant-numeric: tabular-nums; }
.visually-hidden { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); white-space: nowrap; }
.gb-cyc-checks .is-failure { color: var(--warm); }
.gb-cyc-actions { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); }
.gb-cyc-form { display: grid; gap: var(--space-2); justify-items: start; }
.gb-cyc-form textarea, .gb-cyc-form input, .gb-cyc-wide { width: 100%; }
.gb-cyc-select { width: auto; }
.gb-cyc-run { margin-left: var(--space-2); }
.gb-cyc-envs { display: flex; flex-wrap: wrap; gap: var(--space-1); }
.gb-cyc-verify, .gb-cyc-proof, .gb-cyc-update { display: grid; gap: var(--space-2); }
.gb-cyc-verify { gap: var(--space-3); }
.gb-cyc-q { margin: 0; font-size: inherit; }
.gb-cyc-yes { color: var(--ink); font-weight: var(--w-bold); }
.gb-cyc-box { display: grid; gap: var(--space-2); padding: var(--space-3); border: var(--border-w) solid var(--line); border-color: var(--line); border-radius: 12px; }
.gb-cyc-ticks { display: grid; margin: 0; padding: 0; list-style: none; }
.gb-cyc-ticks label { display: flex; align-items: flex-start; gap: var(--space-2); padding: var(--space-2) 0; cursor: pointer; }
.gb-cyc-ticks li + li { border-top: var(--border-w) solid var(--line); }
.gb-cyc-how { display: block; overflow-wrap: anywhere; }
.gb-cyc-proved { display: flex; align-items: flex-start; gap: var(--space-2); padding: var(--space-2) 0; color: var(--ink); }
.gb-cyc-proved > span { color: var(--ink); }
.gb-cyc-ticks input { flex: none; width: 1.25rem; height: 1.25rem; margin: 0; accent-color: var(--cool); }
.gb-cyc-cell .gb-cyc-n { font-size: .8125rem; font-weight: 400; }
.gb-cyc-cells li:first-child .gb-cyc-cell { border-radius: 9px 0 0 9px; }
.gb-cyc-cells li:last-child .gb-cyc-cell { border-radius: 0 9px 9px 0; }
.gb-cyc.is-yours .gb-cyc-cells .is-current .gb-cyc-cell { background: var(--warm); color: var(--on-warm); }
.gb-cyc.is-yours .gb-cyc-now { background: var(--warm-bg); }
.gb-cyc-now :is(.gb-note, .gb-cyc-gate) { color: var(--ink); }
@media (max-width: 47.99rem) {
 .gb-cyc-cells { flex-wrap: nowrap; overflow-x: auto; } }
</style>
