-- An imported level can now be edited, so what a question needs is up to the
-- administrator: a Wireshark question may use an uploaded file instead of
-- pcap_file, and an Nmap question may lose its lab. Answers still carry none.
ALTER TABLE assessment_questions
    DROP CHECK chk_assessment_questions_pool_material,
    ADD CONSTRAINT chk_assessment_questions_pool_material
        CHECK (
            (
                pool IS NULL
                AND difficulty IS NULL
                AND lab_template_version_id IS NULL
                AND pcap_file IS NULL
            )
            OR
            (
                pool IS NOT NULL
                AND parent_question_id IS NULL
            )
        );
